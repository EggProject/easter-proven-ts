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

// TestOwnedIsCheckedLikeTheTypeItWraps verifies that Owned is an identity
// alias for the prover and the runtime checks: the parameter is proven and
// checked as an Item.
func TestOwnedIsCheckedLikeTheTypeItWraps(test *testing.T) {
	test.Parallel()

	result := analyzeResult(test, ownershipTypes+`
export function owned(item: Owned<Item>): PositiveOrZeroNumber { return item.price; }
export function borrowed(item: Item): PositiveOrZeroNumber { return item.price; }
`)
	if len(result.Diagnostics) != settings.EmptyLength {
		test.Fatalf("want no diagnostics, got %+v", result.Diagnostics)
	}

	for _, rewritten := range result.Rewritten {
		owned := strings.Count(rewritten, `"owned parameter item"`)
		borrowed := strings.Count(rewritten, `"borrowed parameter item"`)

		if owned != singleCheck || borrowed != singleCheck {
			test.Fatalf("want one entry check of item in each function, got %d and %d:\n%s", owned, borrowed, rewritten)
		}
	}
}

// singleCheck is the number of entry checks of one parameter.
const singleCheck = 1

// TestUseAfterMoveIsReported verifies CP401 after a move, after a move in one
// branch and in the next iteration of a loop, and that reassigning a let
// makes it usable again.
func TestUseAfterMoveIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
function consume(item: Owned<Item>): number { return item.price; }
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
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:10",
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:13",
		"[CP401] item is used after it was moved into parameter item of consume at src/main.ts:17 "+
			"in an earlier iteration of the loop",
		// The parameter count can be Infinity.
		"[CP200] Contract not proven for end of the for loop in inLoop",
	)
}

// TestMovingABorrowedValueIsReported verifies CP402 for a parameter without
// Owned, a part of one, a variable declared outside the function and a value
// a nested function captured.
func TestMovingABorrowedValueIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
function consume(item: Owned<Item>): number { return item.price; }
const shared: Item = { price: 1 };
export function borrowedParameter(item: Item): number { return consume(item); }
export function partOfABorrow(cart: Cart): number {
  return cart.items.length > 0 ? consume(cart.items[0]) : 0;
}
export function outerVariable(): number { return consume(shared); }
export function captured(): number {
  const item: Item = { price: 1 }; const read = (): number => item.price; return consume(item) + read();
}
export function owned(item: Owned<Item>): number { return consume(item); }
`)
	expectMessages(
		test,
		messages,
		"[CP402] item cannot be moved into parameter item of consume: item is a parameter without Owned",
		"[CP402] cart.items[0] cannot be moved into parameter item of consume: cart is a parameter without Owned",
		"[CP402] shared cannot be moved into parameter item of consume: shared is declared outside this function",
		"[CP200] Contract not proven for argument item of consume in outerVariable",
		"[CP402] item cannot be moved into parameter item of consume: "+
			"item is captured by the function at src/main.ts:16",
	)
}

// TestSecondHolderIsReported verifies CP403 for a borrowed value stored in a
// module variable, in another object and in a returned value, and lent twice
// to one call; CP402 for a borrowed value captured by a function that
// escapes; and that an owned value may be stored and returned.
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
export function owned(cart: Owned<Cart>, item: Owned<Item>): Cart { cart.items.push(item); return cart; }
`)
	expectMessages(
		test,
		messages,
		"[CP403] item is stored in last, a variable declared outside this function: item is a parameter without Owned",
		"[CP403] item is stored in cart.items: item is a parameter without Owned",
		"[CP403] { items: [item] } is returned: item is a parameter without Owned",
		"[CP402] item cannot be moved into the function at src/main.ts:14, which can run after escaping returns: "+
			"item is a parameter without Owned",
		"[CP403] cart and cart.items are passed to both together, and parameter target of both can change them",
		"[CP403] item and (): void => { plain.price = -1; } are passed to change together, "+
			"and parameter target of change can change them",
	)
}

// TestExcludedCallsNeedNoMarker verifies that a borrowed value passed into
// the standard library needs no Owned marker: such a call is not analysed.
func TestExcludedCallsNeedNoMarker(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
export function logged(item: Item): void { console.log(item); }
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

// TestReadonlyBorrowOfAnUnknownCalleeKeepsNoFacts verifies that facts are not
// kept across a call whose callee can change other objects: one that writes
// a module variable, and one that calls a function the prover does not
// analyse.
func TestReadonlyBorrowOfAnUnknownCalleeKeepsNoFacts(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
const outer: Item = { price: 1 };
function writesOuter(view: Priced): void { outer.price = view.price; }
function logs(view: Priced): void { console.log(view.price); }
export function first(): PositiveOrZeroNumber { const item = { price: 5 }; writesOuter(item); return item.price - 5; }
export function second(): PositiveOrZeroNumber { const item = { price: 5 }; logs(item); return item.price - 5; }
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for return value of first",
		"[CP200] Contract not proven for return value of second",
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
export function owned(item: Owned<Item>): void {
  const plain: { price: number } = item;
  plain.price = -1;
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for parameter item.price of changed when it returns")
}

// laterFunctionSource captures carts in functions that can run after the
// call returns, and uses them afterwards or not.
const laterFunctionSource = `
let lastCart: Cart | undefined = undefined;
function consume(cart: Owned<Cart>): number { return cart.items.length; }
export function returned(line: Owned<Item>): Cart {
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
export function borrowed(cart: Cart): void {
  setTimeout((): void => { cart.items.splice(0); }, 0);
}
export function notUsedAfterwards(line: Owned<Item>): void {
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
`

// TestLaterFunctionHoldsWhatItCaptures verifies that a function that can run
// after the call (setTimeout, then, an event handler, a returned function)
// holds the mutable values it captures: a value the function owns moves into
// it, and using, returning or storing the value afterwards is a second holder
// (CP403); a value the function does not own cannot move into it (CP402). A
// value not used afterwards, a readonly value and a value captured by a
// function that runs only during the call are not reported.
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
		"[CP402] cart cannot be moved into the function at src/main.ts:42, which can run after borrowed returns: "+
			"cart is a parameter without Owned",
		"[CP403] cart is used after it was captured by the function at src/main.ts:57, "+
			"which can run after returnedFunction returns",
	)
}

// TestCallbackOfAProjectFunctionKeepsItsBehaviour verifies that a function
// passed to a function of the project keeps the behaviour it had before
// later functions became holders: whether a callback parameter borrows is an
// open question. A captured borrowed value is a second holder, and a
// captured owned value is not reported.
func TestCallbackOfAProjectFunctionKeepsItsBehaviour(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
function run(callback: () => void): void { callback(); }
export function borrowed(cart: Cart): void { run((): void => { cart.items.splice(0); }); }
export function owned(): number {
  const cart: Cart = { items: [] };
  run((): void => { cart.items.splice(0); });
  return cart.items.length;
}
`)
	expectMessages(
		test,
		messages,
		"[CP403] cart is captured by a function that can run after borrowed returns: cart is a parameter without Owned",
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
export function sameOwned<Type>(value: Owned<Type>): Type { return value; }
`)
	expectMessages(
		test,
		messages,
		"[CP403] list is returned: list is a parameter without Owned",
		"[CP403] value is stored in lastPerson, a variable declared outside this function: "+
			"value is a parameter without Owned",
		"[CP403] { list } is returned: list is a parameter without Owned",
		"[CP403] value is returned: value is a parameter without Owned",
	)
}

// TestThisIsABorrowedParameter verifies that this in a method is an implicit
// parameter that borrows its value by default: returning or storing it is a
// second holder, moving it or capturing it in a later function moves what
// the method does not own, and passing it to one call together with a part
// of it is a second holder. A this parameter declared Owned takes ownership:
// the method may return it, and the caller cannot use the receiver
// afterwards.
func TestThisIsABorrowedParameter(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
let lastCounter: Counter | undefined = undefined;
function keep(counter: Owned<Counter>): number { return counter.count; }
class Counter {
  count = 0;
  items: string[] = [];
  self(): Counter { return this; }
  remember(): void { lastCounter = this; }
  give(): number { return keep(this); }
  later(): void { setTimeout((): void => { this.count = 1; }, 0); }
  merge(items: string[]): void { this.items.splice(0); items.splice(0); }
  mergeOwn(): void { this.merge(this.items); }
  close(this: Owned<Counter>): Counter { return this; }
  read(): number { return this.count; }
}
export function closed(counter: Owned<Counter>): number {
  counter.close();
  return counter.count;
}
`)
	expectMessages(
		test,
		messages,
		"[CP403] this is returned: this is an implicit parameter without Owned",
		"[CP403] this is stored in lastCounter, a variable declared outside this function: "+
			"this is an implicit parameter without Owned",
		"[CP402] this cannot be moved into parameter counter of keep: this is an implicit parameter without Owned",
		"[CP402] this cannot be moved into the function at src/main.ts:16, which can run after Counter.later returns: "+
			"this is an implicit parameter without Owned",
		"[CP403] this and this.items are passed to this.merge together, "+
			"and parameter this of this.merge can change them",
		"[CP401] counter is used after it was moved into parameter this of counter.close at src/main.ts:23",
	)
}

// misplacedOwned is the headline of CP404 for Owned<Item>.
const misplacedOwned = "[CP404] Owned<Item> is written outside the type annotation of a parameter"

// TestOwnedOutsideAParameterIsReported verifies CP404: Owned marks only the
// type annotation of a parameter, in the function's own signature, also the
// this parameter.
func TestOwnedOutsideAParameterIsReported(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, ownershipTypes+`
type OwnedItem = Owned<Item>;
export function variable(): number { const item: Owned<Item> = { price: 1 }; return item.price; }
export function result(): Owned<Item> { return { price: 1 }; }
export function element(items: Owned<Item>[]): number { return items.length; }
export class Shelf {
  item: Owned<Item> = { price: 1 };
  take(this: Owned<Shelf>, item: Owned<Item>): void { this.item = item; }
}
`)
	expectMessages(
		test,
		messages,
		misplacedOwned,
		misplacedOwned,
		misplacedOwned,
		misplacedOwned,
		misplacedOwned,
	)
}

// TestDisproofThroughAHypothesisAboutAnUnanalysedValueIsUnproven verifies
// that a counterexample connected to an unanalysed value only through a
// hypothesis is CP200 listing that value, not CP100: lowestPrice is 10, so
// the first price is at least 10, but the prover does not analyse constants
// declared outside the function.
func TestDisproofThroughAHypothesisAboutAnUnanalysedValueIsUnproven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
const lowestPrice = 10;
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
