package analyze_test

import "testing"

// itemType is the object type the tests of objects and arrays use.
const itemType = `
type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };
`

// TestFieldReadCarriesTheFieldCondition verifies that a field of a checked
// object carries the condition of its declared type, and that the
// counterexample names the field.
func TestFieldReadCarriesTheFieldCondition(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function proven(item: Item): PositiveOrZeroNumber { return item.price; }
export function wrong(item: Item): PositiveOrZeroNumber { return item.price - 1; }
`)
	expectMessages(
		test,
		messages,
		"counterexample:  item.price = 0.9999999996395097 => returns -3.6049030427420803e-10",
	)
}

// TestReadonlyFieldIsTheSameValue verifies that a readonly field read twice
// is the same value, also after a call, while a mutable field is read again
// after a call that can change it: a call that writes only other fields cannot.
func TestReadonlyFieldIsTheSameValue(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
class Counter { count: PositiveInteger; constructor(start: PositiveInteger) { this.count = start; } }
function touch(): void {}
export function readonlyField(item: Item): PositiveOrZeroNumber {
  if (item.price > 5) { touch(); return item.price - 5; } return 0;
}
export function mutableField(counter: Counter): PositiveInteger {
  if (counter.count > 1) { return counter.count - 1; } return 1;
}
export function mutableFieldAfterHarmlessCall(counter: Counter): PositiveInteger {
  if (counter.count > 1) { touch(); return counter.count - 1; } return 1;
}
const log: number[] = [];
function touchModule(): void { log.push(1); }
export function readonlyFieldAfterWrite(item: Item): PositiveOrZeroNumber {
  if (item.price > 5) { touchModule(); return item.price - 5; } return 0;
}
export function mutableFieldAfterWrite(counter: Counter): PositiveInteger {
  if (counter.count > 1) { touchModule(); return counter.count - 1; } return 1;
}
export function mutableFieldAfterCall(counter: Counter, change: () => void): PositiveInteger {
  if (counter.count > 1) { change(); return counter.count - 1; } return 1;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of mutableFieldAfterCall",
	)
	expectMessages(test, analyzeSource(test, `
class Counter { count: PositiveInteger; constructor(start: PositiveInteger) { this.count = start; } }
function lower(one: Counter): void { one.count = 1; }
export function mutableFieldAfterItsWrite(counter: Counter, other: Counter): PositiveInteger {
  if (counter.count > 1) { lower(other); return counter.count - 1; } return 1;
}
`), "[CP100] Contract violated: return value of mutableFieldAfterItsWrite")
}

// TestObjectLiteralProvesEachField verifies the obligation of every field of
// an object literal, with the path of the field in the message.
func TestObjectLiteralProvesEachField(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function proven(sku: NonEmptyString, price: PositiveOrZeroNumber): Item { return { sku, price, quantity: 1 }; }
export function wrong(sku: NonEmptyString, price: PositiveOrZeroNumber): Item {
  return { sku, price: price - 1, quantity: 1 };
}
`)
	expectMessages(test, messages, "return value.price of wrong")
}

// TestSpreadCopiesTheFields verifies that a spread copies the fields with
// their facts and that a later field replaces one.
func TestSpreadCopiesTheFields(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function proven(item: Item): Item { return { ...item, quantity: item.quantity }; }
export function wrong(item: Item): Item { return { ...item, quantity: item.quantity - 1 }; }
`)
	expectMessages(test, messages, "return value.quantity of wrong")
}

// TestFieldAndElementWritesAreObligations verifies that a value written to a
// field or an element, or added by push, satisfies the declared type, and
// that a longer length is not proven.
func TestFieldAndElementWritesAreObligations(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
class Counter { count: PositiveInteger; constructor(start: PositiveInteger) { this.count = start; } }
export function field(counter: Counter): void { counter.count = 0; }
export function element(prices: PositiveOrZeroNumber[]): void { prices[0] = -1; }
export function pushed(prices: PositiveOrZeroNumber[]): void { prices.push(1, -1); }
export function length(prices: PositiveOrZeroNumber[]): void { prices.length = 3; }
`)
	expectMessages(
		test,
		messages,
		"value assigned to counter.count in field",
		"value assigned to prices[0] in element",
		"argument items[1] of prices.push in pushed",
		"[CP200] Contract not proven for value assigned to prices.length in length",
	)
}

// TestUnknownObjectIsOneUnprovenObligation verifies that an object the
// prover does not analyse gives one CP200, not a proof and not a
// counterexample.
func TestUnknownObjectIsOneUnprovenObligation(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function parsed(text: string): Item { return JSON.parse(text) as Item; }
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value of parsed")
}

// TestElementReadPastTheEndIsUndefined verifies that an element read at a
// literal index carries the element condition only in bounds, and is
// undefined otherwise.
func TestElementReadPastTheEndIsUndefined(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function proven(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length > 1 ? prices[1] : 0;
}
export function wrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber { return prices[1]; }
`)
	expectMessages(test, messages, "=> returns undefined")
}

// TestArrayLengthIsNeverNegativeZero verifies that the length of an array is
// +0 when it is zero: ArraySetLength and ArrayCreate store ToUint32 of the
// length, a mathematical value converted to a Number, which is never -0
// (ECMAScript 2027 draft, 10.4.2.4 ArraySetLength and 10.4.2.2 ArrayCreate,
// https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html).
// With z3 5.5.0 the length -0 appeared in a counterexample of
// tests/fixtures/arrays-wrong.
func TestArrayLengthIsNeverNegativeZero(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function positiveZero(prices: readonly number[]): Percent {
  return prices.length === 0 ? (1 / prices.length > 0 ? 0 : 200) : 0;
}
`)
	expectMessages(test, messages)
}

// TestArrayLiteralProvesEachElement verifies the obligation of every listed
// element of an array literal, and of the elements of a spread array.
func TestArrayLiteralProvesEachElement(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function listed(first: PositiveOrZeroNumber): readonly PositiveOrZeroNumber[] { return [first, first - 1]; }
export function spread(prices: readonly number[]): readonly PositiveOrZeroNumber[] { return [...prices, 1]; }
`)
	expectMessages(test, messages, "return value[1] of listed", "return value[] of spread")
}

// TestRestArgumentsAreElements verifies that every argument of a rest
// parameter satisfies its element type.
func TestRestArgumentsAreElements(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function count(...prices: PositiveOrZeroNumber[]): number { return prices.length; }
export function wrong(): number { return count(1, -1); }
`)
	expectMessages(test, messages, "argument prices[1] of count in wrong")
}

// TestMapAppliesTheCallbackToEveryElement verifies map with a callback that
// is inlined, and with one whose return type gives the facts.
func TestMapAppliesTheCallbackToEveryElement(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function inlined(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): number => item.price / 2);
}
export function declared(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): PositiveOrZeroNumber => { const half = item.price / 2; return half; });
}
export function wrong(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): number => item.price - 1);
}
`)
	expectMessages(test, messages, "return value[] of wrong")
}

// TestEveryAppliesToEveryElementRead verifies that the fact of every holds
// for elements read after it and for elements read before it.
func TestEveryAppliesToEveryElementRead(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function after(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && values.every((value: number): boolean => value >= 0 && value <= 1)) { return values[0]; }
  return 0;
}
export function before(values: readonly number[]): PositiveOrZeroNumber {
  const first = values[0];
  if (values.length > 0 && values.every((value: number): boolean => value >= 0 && value <= 1)) { return first; }
  return 0;
}
export function wrong(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && values.every((value: number): boolean => value <= 1)) { return values[0]; }
  return 0;
}
`)
	expectMessages(test, messages, "return value of wrong")
}

// TestWitnessExistsOnlyInItsCase verifies that the witness element of every
// is an element only when every is false: two every that are both true for
// an empty array do not contradict each other.
func TestWitnessExistsOnlyInItsCase(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function both(values: readonly number[]): PositiveOrZeroNumber {
  const positive = values.every((value: number): boolean => value > 0);
  const negative = values.every((value: number): boolean => value < 0);
  return positive && negative ? values.length - 1 : 0;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of both")
}

// TestSomeAndFindHaveAWitness verifies some (no element satisfies the
// callback when it is false) and find (the result satisfies the callback or
// is undefined).
func TestSomeAndFindHaveAWitness(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, itemType+`
export function some(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && !values.some((value: number): boolean => !(value >= 0 && value <= 1))) { return values[0]; }
  return 0;
}
export function find(items: readonly Item[]): PositiveOrZeroNumber {
  const found = items.find((item: Item): boolean => item.price > 10);
  return found === undefined ? 0 : found.price - 10;
}
export function findWrong(items: readonly Item[]): PositiveOrZeroNumber {
  const found = items.find((item: Item): boolean => item.price > 10);
  return found === undefined ? 0 : found.price - 11;
}
`)
	expectMessages(test, messages, "return value of findWrong")
}

// TestIncludesUsesSameValueZero verifies that includes finds NaN: with ===
// the second branch would return -1 for NaN.
func TestIncludesUsesSameValueZero(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function proven(value: number): PositiveOrZeroNumber {
  return [NaN].includes(value) ? 0 : Number.isNaN(value) ? -1 : 0;
}
export function wrong(value: number): PositiveOrZeroNumber { return [0, -1].includes(value) ? value : 0; }
`)
	expectMessages(test, messages, "value = -1 => returns -1")
}

// TestFilterAndFlatMapElements verifies the elements of filter (elements of
// the source that satisfy the callback) and flatMap (elements of the arrays
// the callback returns).
func TestFilterAndFlatMapElements(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function filtered(values: readonly number[]): readonly PositiveOrZeroNumber[] {
  return values.filter((value: number): boolean => value >= 0 && value <= 1);
}
export function flattened(lists: readonly (readonly PositiveOrZeroNumber[])[]): readonly PositiveOrZeroNumber[] {
  return lists.flatMap((list: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] => [...list]);
}
export function flattenedWrong(lists: readonly (readonly number[])[]): readonly PositiveOrZeroNumber[] {
  return lists.flatMap((list: readonly number[]): readonly number[] => [...list]);
}
`)
	expectMessages(test, messages, "return value[] of flattenedWrong")
}

// TestReduceIsALoopAndSortIsAPermutation verifies that reduce runs as a loop
// (summing PositiveOrZeroNumber values can reach Infinity, which unrolling two
// iterations shows) and that the elements of a sorted copy keep their facts.
func TestReduceIsALoopAndSortIsAPermutation(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function total(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return values.reduce((sum: number, value: number): number => sum + value, 0);
}
export function sorted(values: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return [...values].sort((left: number, right: number): number => left - right);
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of total can break PositiveOrZeroNumber",
	)
}

// TestRecursiveTypeEnds verifies that the obligations and the runtime check
// of a recursive type end, and that a wrong value deep in it is found.
func TestRecursiveTypeEnds(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
type Tree = { readonly size: PositiveOrZeroNumber; readonly children: readonly Tree[] };
function size(tree: Tree): PositiveOrZeroNumber { return tree.size; }
export function passed(tree: Tree): PositiveOrZeroNumber { return size(tree); }
export function wrapped(tree: Tree): Tree { return { size: tree.size, children: [tree] }; }
export function wrong(tree: Tree): Tree { return { size: 1, children: [{ size: -1, children: [] }] }; }
`)
	expectMessages(test, messages, "return value.children[0].size of wrong")
}

// TestCallbackSeesTheBindingsOfItsCall verifies that a callback applied to an
// element read later still sees the bindings of the time the method was
// called: limit changes after filter.
func TestCallbackSeesTheBindingsOfItsCall(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function laterLimit(values: readonly number[]): PositiveOrZeroNumber {
  let limit = 0;
  const kept = values.filter((value: number): boolean => value >= limit && value <= 1);
  limit = -5;
  return kept.length > 0 ? kept[0] - limit - 5 : 0;
}
export function wrong(values: readonly number[]): PositiveOrZeroNumber {
  let limit = -1;
  const kept = values.filter((value: number): boolean => value >= limit && value <= 1);
  limit = 0;
  return kept.length > 0 ? kept[0] : 0;
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value of wrong")
}

// TestUndefinedIsAValueOfTheTypesThatAcceptIt is the regression test of a
// false CP100: returning undefined where the declared type accepts it (void,
// unknown, a union with undefined of more than two members) was reported
// with the counterexample "returns undefined". A type that does not accept
// undefined still needs a defined value.
func TestUndefinedIsAValueOfTheTypesThatAcceptIt(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function nothing(): void { return undefined; }
export function anything(): unknown { return undefined; }
export function either(flag: boolean): "open" | "closed" | undefined { return flag ? "open" : undefined; }
type Priced = { readonly price: PositiveOrZeroNumber };
export function wrong(): Priced { return undefined as unknown as Priced; }
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")
}
