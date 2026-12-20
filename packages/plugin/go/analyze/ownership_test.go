package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// ownershipTypes are the object types the ownership tests use.
const ownershipTypes = `
type Item = { price: NonNegative };
type Cart = { items: Item[] };
type Priced = { readonly price: NonNegative };
type Log = { entries: NonNegative[] };
`

// TestOwnedIsCheckedLikeTheTypeItWraps verifies that Owned is an identity
// alias for the prover and the runtime checks: the parameter is proven and
// checked as an Item.
func TestOwnedIsCheckedLikeTheTypeItWraps(test *testing.T) {
	test.Parallel()

	result := analyzeResult(test, ownershipTypes+`
export function owned(item: Owned<Item>): NonNegative { return item.price; }
export function borrowed(item: Item): NonNegative { return item.price; }
`)
	if len(result.Diagnostics) != emptyLength {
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
// module variable, in another object and in a returned value, captured by a
// function that escapes, and lent twice to one call; and that an owned value
// may be stored and returned.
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
export function inline(cart: Cart, limit: NonNegative): number {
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
		"[CP403] item is captured by a function that can run after escaping returns: "+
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
export function kept(log: Log): NonNegative {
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

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: configuration.DefaultRlimit}
	result := analyzeModule(test, libraryImport+keptSource, solver, withoutOwnership)

	messages := make([]string, emptyLength, len(result.Diagnostics))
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
export function first(): NonNegative { const item = { price: 5 }; writesOuter(item); return item.price - 5; }
export function second(): NonNegative { const item = { price: 5 }; logs(item); return item.price - 5; }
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
export function stronger(item: { price: number }): NonNegative {
  if (!Number.isFinite(item.price) || item.price < 0) { return 0; }
  discount(item);
  return item.price;
}
export function weaker(item: Item): NonNegative { breakPrice(item); return item.price; }
export function previous(item: Item): NonNegative {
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
export function unchanged(item: Item): NonNegative {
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
