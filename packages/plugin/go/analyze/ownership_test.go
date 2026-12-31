package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// ownershipTypes are the object types the ownership tests use.
const ownershipTypes = `
type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };
type Priced = { readonly price: PositiveOrZeroNumber };
type Log = { entries: PositiveOrZeroNumber[] };
`

// consumeFunction stores its argument where it outlives the call.
const consumeFunction = `
let taken: Item | undefined = undefined;
function consume(item: Item): number { const price = item.price; taken = item; return price; }
`

// TestUseAfterMoveIsReported verifies CP401 after a move, after a move in one
// branch and in the next iteration of a loop, and that reassigning a let
// makes it usable again.
func TestUseAfterMoveIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+consumeFunction+`
export function afterMove(): number {
  const item: Item = { price: 1 }; consume(item); return item.price;
}
export function afterBranch(condition: boolean): number {
  const item: Item = { price: 1 }; if (condition) { consume(item); } return item.price;
}
export function inLoop(count: number): number {
  const item: Item = { price: 1 }; let total = 0;
  for (let index = 0; index < count; index++) { total = consume(item); }
  return total;
}
export function reassigned(): number {
  let item: Item = { price: 1 }; consume(item); item = { price: 2 }; return item.price;
}
`)
	expectMessages(
		test,
		messages,
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:12, "+
			storedAtLineNine,
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:15, "+
			storedAtLineNine,
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:19 "+
			"in an earlier iteration of the loop, which stores it at src/main.ts:9",
		// The parameter count can be Infinity.
		"[CP200] Contract not proven for end of the for loop in inLoop",
	)
}

// TestMovingABorrowedValueIsReported verifies CP402 for a variable declared
// outside the function and a value a nested function captured, and that a
// parameter and a part of one may be given away: the caller gets the error
// when it uses the argument afterwards.
func TestMovingABorrowedValueIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+consumeFunction+`
const shared: Item = { price: 1 };
export function givenAway(item: Item): number { return consume(item); }
export function partGivenAway(cart: Cart): number {
  return cart.items.length > 0 ? consume(cart.items[0]) : 0;
}
export function outerVariable(): number { return consume(shared); }
export function captured(): number {
  const item: Item = { price: 1 }; const read = (): number => item.price; return consume(item) + read();
}
export function caller(): number { const item: Item = { price: 1 }; givenAway(item); return item.price; }
`)
	expectMessages(
		test,
		messages,
		"[CP402] shared cannot be moved into parameter item of consume, which stores it at src/main.ts:9: "+
			"shared is declared outside this function",
		"[CP402] item cannot be moved into parameter item of consume, which stores it at src/main.ts:9: "+
			"item is captured by the function at src/main.ts:18",
		"[CP401] item is used after it was moved into parameter item of givenAway at src/main.ts:20, "+
			storedAtLineNine,
	)
}

// TestSecondHolderIsReported verifies CP403 for a value lent twice to one
// call that changes it, and that a parameter may be stored in a module
// variable, in another object and in a returned value, and captured by a
// function that runs later: its caller gives it away.
func TestSecondHolderIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
let last: Item | undefined = undefined;
function both(target: Cart, source: Item[]): void { target.items.splice(0); source.splice(0); }
function look(first: Priced, second: Priced): number { return first.price + second.price; }
export function moduleVariable(item: Item): void { last = item; }
export function field(cart: Cart, item: Item): void { cart.items.push(item); }
export function returned(item: Item): Cart { return { items: [item] }; }
export function escaping(item: Item): void { setTimeout((): void => { item.price = 0; }, 0); }
export function twice(cart: Cart): void { both(cart, cart.items); }
export function readTwice(item: Item): number { return look(item, item); }
function change(target: Item, after: () => void): void { target.price = 1; after(); }
export function callbackTogether(): void {
  const item: Item = { price: 1 }; const plain: { price: number } = item;
  change(item, (): void => { plain.price = -1; });
}
export function inline(cart: Cart, limit: PositiveOrZeroNumber): number {
  return cart.items.filter((item: Item): boolean => item.price < limit).length;
}
export function owned(cart: Cart, item: Item): Cart { cart.items.push(item); return cart; }
`)
	expectMessages(
		test,
		messages,
		"[CP403] cart and cart.items are passed to both together, and parameter target of both can change them",
		"[CP403] item and (): void => { plain.price = -1; } are passed to change together, "+
			"and parameter target of change can change them",
	)
}

// An object that nobody gives away stays with its first holder: stored in an
// argument, or in the object a constructor makes, it would have a second one
// in the caller. A local object may hold it, and then may not be returned.
func TestValueOfAnotherHolderStoredInAnArgumentIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
const sample: Item = { price: 1 };
export function pushed(cart: Cart): void { cart.items.push(sample); }
export function assigned(cart: Cart): void { cart.items = [sample]; }
export function weaker(rows: { price: number }[]): void { rows.push(sample); }
export function ended(cart: Cart): () => void { return (): void => { cart.items.push(sample); }; }
export class Box { item: Item; constructor() { this.item = sample; } }
export class Listed { price: number = 0; constructor(all: Listed[]) { all.push(this); } }
export class Itself { me: Itself | undefined = undefined; constructor() { this.me = this; } }
export function local(): number { const cart: Cart = { items: [] }; cart.items.push(sample); return cart.items.length; }
export function localReturned(): Cart { const cart: Cart = { items: [] }; cart.items.push(sample); return cart; }
`)
	expectMessages(
		test,
		messages,
		"[CP403] sample is stored in cart.items: sample is declared outside this function",
		"[CP403] [sample] is stored in cart.items: sample is declared outside this function",
		"[CP403] sample is stored in rows: sample is declared outside this function",
		"[CP403] sample is stored in cart.items: sample is declared outside this function",
		"[CP403] sample is stored in this.item: sample is declared outside this function",
		"[CP403] this is stored in all: this is the object the constructor makes",
		"[CP403] cart is returned: sample is declared outside this function",
	)
}

// A new Map, Set or Date is a copy: it holds what its elements hold, and
// nothing of its argument when they are no objects.
func TestNewCollectionHoldsItsElements(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
const names: string[] = ["tea"];
const prices: Map<string, number> = new Map([["tea", 1]]);
const items: Map<string, Plain> = new Map([["tea", { price: 1 }]]);
type Plain = { price: number };
const day: Date = new Date(0);
export function copiedNames(): Set<string> { return new Set(names); }
export function copiedPrices(): Map<string, number> { return new Map(prices); }
export function copiedDay(): Date { return new Date(day); }
export function copiedItems(): Map<string, Plain> { return new Map(items); }
`)
	expectMessages(test, messages, "[CP403] new Map(items) is returned: items is declared outside this function")
}

// TestLibraryCallThatReadsBorrows verifies that a value passed to a function
// of the standard library that only reads it is not given away.
func TestLibraryCallThatReadsBorrows(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
export function logged(item: Item): number { console.log(item); return item.price; }
`)
	expectMessages(test, messages)
}

// keptSource lends a fresh object to a readonly parameter of a function that
// changes only its log: the facts of the object are kept only because
// ownership proves that the log is not the object.
const keptSource = ownershipTypes + `
function record(log: Log, view: Priced): void { log.entries.push(view.price); }
export function kept(log: Log): PositiveOrZeroNumber {
  const item = { price: 5 };
  record(log, item);
  return item.price - 5;
}
`

// TestReadonlyBorrowKeepsFactsOnlyWithOwnership verifies that a readonly
// borrow keeps the facts of the argument, and shows once that without
// ownership the same proof is CP200.
func TestReadonlyBorrowKeepsFactsOnlyWithOwnership(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, keptSource))

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	result := analyzeModule(test, libraryImport+keptSource, solver, withoutOwnership)

	messages := make([]string, settings.EmptyLength, len(result.Diagnostics))
	for _, reported := range result.Diagnostics {
		messages = append(messages, reported.Message)
	}

	expectMessages(test, messages, "[CP200] Contract not proven for return value of kept")
}

// TestReadArgumentKeepsItsFacts verifies that an argument the callee only
// reads keeps its facts, also when the callee writes a module variable or
// calls a function the prover does not analyse: neither holds the argument.
// The facts of another value end with such a call.
func TestReadArgumentKeepsItsFacts(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
const outer: Item = { price: 1 };
function writesOuter(view: Priced): void { outer.price = view.price; }
function logs(view: Priced): void { console.log(view.price); }
export function first(): PositiveOrZeroNumber { const item = { price: 5 }; writesOuter(item); return item.price - 5; }
export function second(): PositiveOrZeroNumber { const item = { price: 5 }; logs(item); return item.price - 5; }
export function third(other: Item, item: Priced): PositiveOrZeroNumber {
  if (other.price < 5) { return 0; } writesOuter(item); return other.price - 5;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of third",
	)
}

// TestMutableBorrowRecomputesFactsFromTheCalleeContract verifies that after a
// mutable borrow the argument has the facts of the callee's parameter type,
// stronger or weaker than its own, and none it had before.
func TestMutableBorrowRecomputesFactsFromTheCalleeContract(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
function discount(target: Item): void { target.price = target.price / 2; }
function breakPrice(target: { price: number }): void { target.price = -1; }
export function stronger(item: { price: number }): PositiveOrZeroNumber {
  if (!Number.isFinite(item.price) || item.price < 0) { return 0; }
  discount(item);
  return item.price;
}
export function weaker(item: Item): PositiveOrZeroNumber { breakPrice(item); return item.price; }
export function previous(item: Item): PositiveOrZeroNumber {
  const before = item.price; discount(item); return before - item.price;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of weaker",
		"[CP100] Contract violated: parameter item.price of weaker when it returns",
		"[CP100] Contract violated: return value of previous",
	)
}

// TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItReturns verifies
// that a borrowed parameter written through a reference without its
// contract is CP200 when the function returns: its caller relies on its
// type, and without a change through such a reference it is proven.
func TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItReturns(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
export function changed(item: Item): void {
  const plain: { price: number } = item;
  plain.price = -1;
}
export function unchanged(item: Item): PositiveOrZeroNumber {
  const plain: { price: number } = item;
  return item.price + plain.price * 0;
}
export function returned(item: Item): void {
  const plain: { price: number } = item;
  plain.price = -1;
}
`)
	expectMessages(test, messages,
		"[CP100] Contract violated: value assigned to plain.price in changed",
		"[CP200] Contract not proven for parameter item.price of changed when it returns",
		"[CP100] Contract violated: value assigned to plain.price in returned",
		"[CP200] Contract not proven for parameter item.price of returned when it returns")
}

// laterFunctionSource captures carts in functions that can run after the
// call returns, and uses them afterwards or not.
const laterFunctionSource = `
let lastCart: Cart | undefined = undefined;
function consume(cart: Cart): number { return cart.items.length; }
export function returned(line: Item): Cart {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.push(line); }, 0);
  return cart;
}
export function stored(): void {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.splice(0); }, 0);
  lastCart = cart;
}
export function read(): number {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.splice(0); }, 0);
  return cart.items.length;
}
export function moved(): number {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.splice(0); }, 0);
  return consume(cart);
}
export function capturedTwice(): void {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.splice(0); }, 0);
  setTimeout((): void => { cart.items.splice(0); }, 0);
}
export function inALoop(count: number): void {
  const cart: Cart = { items: [] };
  for (let index = 0; index < count; index++) {
    setTimeout((): void => { cart.items.splice(0); }, 0);
  }
}
export function givenAway(cart: Cart): void {
  setTimeout((): void => { cart.items.splice(0); }, 0);
}
export function notUsedAfterwards(line: Item): void {
  const cart: Cart = { items: [] };
  setTimeout((): void => { cart.items.push(line); }, 0);
}
export function readonlyValue(prices: readonly PositiveOrZeroNumber[]): number {
  setTimeout((): void => { console.log(prices.length); }, 0);
  return prices.length;
}
export function onlyDuringTheCall(cart: Cart): number {
  return cart.items.filter((item: Item): boolean => item.price > 0).length + cart.items.length;
}
export function returnedFunction(): () => number {
  const cart: Cart = { items: [] };
  const count = (): number => cart.items.length;
  cart.items.splice(0);
  return count;
}
export class Poller {
  private timer: object | undefined = undefined;
  private ticks = 0;
  start(later: (callback: () => void) => object): void {
    this.timer = later((): void => {
      this.ticks += 1;
    });
  }
}
`

// TestLaterFunctionHoldsWhatItCaptures verifies that a function that can run
// after the call (setTimeout, then, an event handler, a returned function)
// holds the mutable values it captures: a value the function owns moves into
// it, and using, returning or storing the value afterwards is a second holder
// (CP403). A parameter moves into it for the caller (givenAway). A value not
// used afterwards, a readonly value and a value captured by a function that
// runs only during the call are not reported. The message names a loop only
// where one is.
func TestLaterFunctionHoldsWhatItCaptures(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+laterFunctionSource)
	expectMessages(
		test,
		messages,
		"[CP403] cart is used after it was captured by the function at src/main.ts:12, "+
			"which can run after returned returns",
		"[CP403] cart is used after it was captured by the function at src/main.ts:17, "+
			"which can run after stored returns",
		"[CP403] cart is used after it was captured by the function at src/main.ts:22, "+
			"which can run after read returns",
		"[CP403] cart is used after it was captured by the function at src/main.ts:27, "+
			"which can run after moved returns",
		"[CP403] cart is used after it was captured by the function at src/main.ts:32, "+
			"which can run after capturedTwice returns",
		"[CP403] cart is used after it was captured by the function at src/main.ts:38, "+
			"which can run after inALoop returns, in an earlier iteration of the loop",
		// The parameter count can be Infinity.
		"[CP200] Contract not proven for end of the for loop in inALoop",
		"[CP403] cart is used after it was captured by the function at src/main.ts:57, "+
			"which can run after returnedFunction returns",
		"[CP403] this is used after it was captured by the function at src/main.ts:65, "+
			"which can run after Poller.start returns.",
	)
}

// TestCallbackOfAProjectFunction verifies that a function passed to a
// function of the project runs during the call when the body only calls it,
// and later when the body stores it: then it holds what it captures.
func TestCallbackOfAProjectFunction(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
function run(callback: () => void): void { callback(); }
let kept: () => void = (): void => undefined;
function keep(callback: () => void): void { kept = callback; }
export function during(cart: Cart): number { run((): void => { cart.items.splice(0); }); return cart.items.length; }
export function later(): number {
  const cart: Cart = { items: [] };
  keep((): void => { cart.items.splice(0); });
  return cart.items.length;
}
`)
	expectMessages(
		test,
		messages,
		"[CP403] cart is used after it was captured by the function at src/main.ts:14, "+
			"which can run after later returns",
	)
}

// TestEveryMutableValueHasOneHolder verifies that ownership covers every
// mutable object and array, also those whose types carry no library
// contract: their TypeScript types are conditions too, and a type parameter
// can be such a type. Readonly values, numbers, strings and functions have no
// holder.
func TestEveryMutableValueHasOneHolder(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
type Person = { name: string };
let lastPerson: Person | undefined = undefined;
export function names(list: string[]): string[] { return list; }
export function person(value: Person): void { lastPerson = value; }
export function inside(list: string[]): { list: string[] } { return { list }; }
export function readonlyNames(list: readonly string[]): readonly string[] { return list; }
export function readonlyPerson(value: { readonly name: string }): { readonly name: string } { return value; }
export function text(value: string): string { return value; }
export function callback(value: () => void): () => void { return value; }
export function same<Type>(value: Type): Type { return value; }
let lastValue: unknown = undefined;
export function remember<Type>(value: Type): void { lastValue = value; }
export function use(): void {
  const list = ["a"]; const held = inside(names(list)); held.list.push("b"); list.push("c");
  const someone: Person = { name: "a" }; person(someone); someone.name = "b";
  const other = same({ name: "a" }); remember(other); other.name = "b";
  const fixed: readonly string[] = readonlyNames(list); remember(fixed); fixed.join();
  const word = text("a"); remember(word); text(word);
}
`)
	expectMessages(
		test,
		messages,
		"[CP401] someone is used after it was moved into parameter value of person at src/main.ts:22",
		"[CP401] other is used after it was moved into parameter value of remember at src/main.ts:23",
		"[CP401] fixed is used after it was moved into parameter value of remember at src/main.ts:24",
	)
}

// TestThisIsAParameter verifies that this in a method is an implicit
// parameter: a method may return it, and one that stores it, gives it away or
// captures it in a function that runs later takes the receiver from its
// caller. Passing it to one call together with a part of it is a second
// holder.
func TestThisIsAParameter(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
let lastCounter: Counter | undefined = undefined;
function keep(counter: Counter): number { const count = counter.count; lastCounter = counter; return count; }
class Counter {
  count = 0;
  items: string[] = [];
  self(): Counter { return this; }
  remember(): void { lastCounter = this; }
  give(): number { return keep(this); }
  later(): void { setTimeout((): void => { this.count = 1; }, 0); }
  merge(items: string[]): void { this.items.splice(0); items.splice(0); }
  mergeOwn(): void { this.merge(this.items); }
  close(this: Counter): void { lastCounter = this; }
  read(): number { return this.count; }
}
export function returned(counter: Counter): number { return counter.self().count + counter.count; }
export function remembered(counter: Counter): number { counter.remember(); return counter.count; }
export function given(counter: Counter): number { counter.give(); return counter.count; }
export function captured(counter: Counter): number { counter.later(); return counter.count; }
export function closed(counter: Counter): number { counter.close(); return counter.count; }
`)
	expectMessages(
		test,
		messages,
		"[CP403] this and this.items are passed to this.merge together, "+
			"and parameter this of this.merge can change them",
		"[CP401] counter is used after it was moved into parameter this of counter.remember at src/main.ts:23, "+
			"which stores it at src/main.ts:14",
		"[CP401] counter is used after it was moved into parameter this of counter.give at src/main.ts:24, "+
			storedAtLineNine,
		"[CP401] counter is used after it was moved into parameter this of counter.later at src/main.ts:25, "+
			"which stores it at src/main.ts:16",
		"[CP401] counter is used after it was moved into parameter this of counter.close at src/main.ts:26, "+
			"which stores it at src/main.ts:19",
	)
}

// TestDisproofThroughAHypothesisAboutAnUnanalysedValueIsUnproven verifies
// that a counterexample connected to an unanalysed value only through a
// hypothesis is CP200 listing that value, not CP100: lowestPrice is 10, so
// the first price is at least 10, but the prover does not calculate Math.ceil
// for a constant declared outside the function.
func TestDisproofThroughAHypothesisAboutAnUnanalysedValueIsUnproven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
const lowestPrice = Math.ceil(9.5);
export function firstPrice(prices: readonly number[]): PositiveOrZeroNumber {
  if (prices.length > 0 && prices.every((price: number): boolean => Number.isFinite(price) && price >= lowestPrice)) {
    return prices[0];
  }
  return 0;
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for return value of firstPrice",
	)

	if !strings.Contains(messages[firstMessage], "lowestPrice (declared outside this function)") {
		test.Errorf("want the unanalysed value listed:\n%s", messages[firstMessage])
	}
}

// firstMessage is the position of the first diagnostic.
const firstMessage = 0

// The static fields of a class and the variables of a namespace live as long as
// the module, like one of its variables: whoever gets one of these objects under
// a type without its conditions could break them.
func TestValueOfADeclarationIsNotGivenAwayWithoutItsConditions(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
type Good = { price: PositiveOrZeroNumber };
type Weak = { price: number };
class Shop {
  static readonly kept: Good = { price: 1 };
  static readonly order: { item: Good } = { item: { price: 1 } };
  static readonly plain: Weak = { price: 1 };
  static other: Weak | undefined;
}
class Holder { constructor(private readonly item: Weak) {} lower(): void { this.item.price = -1; } }
namespace Inner { export const kept: Good = { price: 1 }; }
export function returned(): Weak { return Shop.kept; }
export function part(): Weak { return Shop.order.item; }
export function either(first: boolean): Weak { return first ? Shop.kept : { price: 2 }; }
export function moved(): Holder { return new Holder(Shop.kept); }
export function inner(): Weak { return Inner.kept; }
export function same(): Weak { return Shop.plain; }
export function lazy(): Weak { return Shop.other ??= { price: 1 }; }
export function chosen(first: boolean): typeof Shop | undefined { return first ? Shop : undefined; }
`)

	expectMessages(test, messages,
		"[CP403] Shop.kept is returned: Shop is declared outside this function",
		"[CP403] Shop.order.item is returned: Shop is declared outside this function",
		"[CP403] first ? Shop.kept : { price: 2 } is returned: Shop is declared outside this function",
		"[CP402] Shop.kept cannot be moved into parameter item of Holder",
		"[CP403] Inner.kept is returned: Inner is declared outside this function",
	)
}
