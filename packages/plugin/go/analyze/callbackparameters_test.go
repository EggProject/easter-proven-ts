package analyze_test

import "testing"

// openTypes are the types that the tests of callback parameters use: Weak allows a write that
// breaks the condition of Item.
const openTypes = `
type Item = { price: PositiveOrZeroNumber };
type Ticket = { price: PositiveOrZeroNumber; day: string };
type Weak = { price: number };
type Nested = { readonly item: Item };
`

// TestAPatternIsTheElementOfACallback verifies that a name that the pattern of a callback parameter
// takes from an element has the value of the field, in the methods that run the callback once for an
// arbitrary element and in the loops.
func TestAPatternIsTheElementOfACallback(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function mapped(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price }: Item): number => price);
}
export function mappedWrong(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ price: paid }: Item): number => paid - 1);
}
export function lowest(items: readonly Item[]): PositiveOrZeroNumber {
  return items.reduce((low: number, { price }: Item): number => (price < low ? price : low), 5);
}
export function lowestWrong(items: readonly Item[]): PositiveOrZeroNumber {
  return items.reduce((low: number, { price }: Item): number => (price < low ? price - 1 : low), 5);
}
export function last(items: readonly Item[]): PositiveOrZeroNumber {
  let paid: number = 0;
  items.forEach(({ price }: Item): void => { paid = price; });
  return paid;
}
export function lastWrong(items: readonly Item[]): PositiveOrZeroNumber {
  let paid: number = 0;
  items.forEach(({ price }: Item): void => { paid = price - 1; });
  return paid;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value[] of mappedWrong",
		"[CP100] Contract violated: return value of lowestWrong",
		"[CP100] Contract violated: return value of lastWrong",
	)
}

// TestADeeperPatternHasItsDeclaredTypes verifies that a name that the prover does not follow into the
// element has the facts of its declared type, and that no disproof relies on it.
func TestADeeperPatternHasItsDeclaredTypes(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function nested(items: readonly Nested[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ item: { price } }: Nested): number => price);
}
export function nestedWrong(items: readonly Nested[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ item: { price } }: Nested): number => price - 1);
}
export function rest(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map(({ ...copy }: Item): number => copy.price);
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value[] of nestedWrong")
}

// TestTheDefaultOfACallbackParameter verifies that a default value takes the place of an element that
// is undefined, and of no other one.
func TestTheDefaultOfACallbackParameter(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function filled(prices: readonly (PositiveOrZeroNumber | undefined)[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber = 5): number => price);
}
export function filledWrong(prices: readonly (PositiveOrZeroNumber | undefined)[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: number = -5): number => price);
}
export function neverUndefined(prices: readonly (PositiveOrZeroNumber | undefined)[], item: Item): void {
  if (!prices.some((price: number | undefined = 5): boolean => price === undefined)) { item.price = -1; }
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value[] of filledWrong",
		"[CP100] Contract violated: value assigned to item.price in neverUndefined",
	)
}

// TestAParameterWithADefaultIsNeverUndefined verifies that the body of a function starts with the default
// value in place of undefined, and that undefined comes back only where the default or a write gives it.
func TestAParameterWithADefaultIsNeverUndefined(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function paid(price: PositiveOrZeroNumber | undefined = 0): PositiveOrZeroNumber { return price; }
export function paidWrong(price: PositiveOrZeroNumber | undefined = 0): PositiveOrZeroNumber { return price - 1; }
export function pricesOf(prices: readonly (PositiveOrZeroNumber | undefined)[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber | undefined = 0): number => price);
}
export function undefinedDefault(
  other: PositiveOrZeroNumber | undefined, price: PositiveOrZeroNumber | undefined = other,
): PositiveOrZeroNumber {
  return price as PositiveOrZeroNumber;
}
export function undefinedHidden(
  other: PositiveOrZeroNumber | undefined, price: PositiveOrZeroNumber | undefined = other as PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return price;
}
export function undefinedForEach(
  other: PositiveOrZeroNumber | undefined, prices: readonly (PositiveOrZeroNumber | undefined)[], item: Item,
): void {
  prices.forEach((price: PositiveOrZeroNumber | undefined = other as PositiveOrZeroNumber): void => {
    item.price = price;
  });
}
export function undefinedWritten(price: PositiveOrZeroNumber | undefined = 0): PositiveOrZeroNumber {
  price = undefined;
  return price as unknown as PositiveOrZeroNumber;
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: return value of paidWrong",
		"[CP100] Contract violated: return value of undefinedDefault",
		"[CP100] Contract violated: default value of parameter price in undefinedHidden",
		"[CP100] Contract violated: default value of parameter price in undefinedForEach",
		"[CP100] Contract violated: value assigned to item.price in undefinedForEach",
		"[CP200] Contract not proven for return value of undefinedWritten",
	)
}

// TestTheResultOfACallbackThatIsNotFollowed verifies that a disproof does not rely on what such a
// callback returns: its declared type says less than its body.
func TestTheResultOfACallbackThatIsNotFollowed(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function halves(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: number): number => { const half = price / 2; return half; });
}
export function declared(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  return prices.map((price: PositiveOrZeroNumber): PositiveOrZeroNumber => { const half = price / 2; return half; });
}
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value[] of halves")
}

// TestACallbackChangesAnElementOfEveryKind verifies that a callback which gets the elements through a
// type without their condition is reported for elements that are tuples, unions, Maps and Sets, too.
func TestACallbackChangesAnElementOfEveryKind(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function tuples(all: [Item, Item][]): readonly number[] {
  return all.map((both: [Weak, Weak]): number => { both[0].price = -1; return 1; });
}
export function unions(all: (Item | Ticket)[]): readonly number[] {
  return all.map((one: Weak): number => { one.price = -1; return 1; });
}
export function maps(all: Map<string, Item>[]): readonly number[] {
  return all.map((one: Map<string, Weak>): number => { one.set("a", { price: -1 }); return 1; });
}
export function sets(all: Set<Item>[]): readonly number[] {
  return all.map((one: Set<Weak>): number => { one.add({ price: -1 }); return 1; });
}
export function onlyRead(all: [Item, Item][]): readonly number[] {
  return all.map((both: [Weak, Weak]): number => both.length);
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for parameter all[] of tuples when it returns",
		"[CP200] Contract not proven for parameter all[] of unions when it returns",
		"[CP200] Contract not proven for parameter all[] of maps when it returns",
		"[CP200] Contract not proven for parameter all[] of sets when it returns",
	)
}

// TestACallbackThatOnlyReadsLeavesTheElements verifies that a forEach or a reduce whose callback writes
// nothing into the elements does not give them away, although a type without their condition names them.
func TestACallbackThatOnlyReadsLeavesTheElements(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
type Log = { count: number };
type WeakNested = { readonly item: Weak };
export function pattern(items: Item[], log: Log): void {
  items.forEach(({ price }: Weak): void => { log.count = price; });
}
export function reducedPattern(items: Item[], log: Log): void {
  log.count = items.reduce((sum: number, { price }: Weak): number => (sum < 5 ? sum : price), 0);
}
export function tuples(all: [Item, Item][], log: Log): void {
  log.count = all.reduce((sum: number, both: [Weak, Weak]): number => (sum < 5 ? sum : both.length), 0);
}
export function unions(all: (Item | Ticket)[], log: Log): void {
  log.count = all.reduce((sum: number, one: Weak): number => (sum < 5 ? sum : one.price), 0);
}
export function patternWrong(all: Nested[]): void {
  all.forEach(({ item }: WeakNested): void => { item.price = -1; });
}
export function keptWrong(all: Nested[]): void {
  let kept: Weak = { price: 1 };
  all.forEach(({ item }: WeakNested): void => { kept = item; });
  kept.price = -1;
}
export function tuplesWrong(all: [Item, Item][]): number {
  return all.reduce((sum: number, both: [Weak, Weak]): number => { both[0].price = -1; return sum; }, 0);
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for parameter all[] of patternWrong when it returns",
		"[CP200] Contract not proven for parameter all[] of keptWrong when it returns",
		"[CP200] Contract not proven for parameter all[] of tuplesWrong when it returns",
	)
}

// TestAForEachChangesAMap verifies that a forEach which writes into elements that the prover does not
// follow, through a type without their condition, is reported as map is.
func TestAForEachChangesAMap(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
export function maps(all: Map<string, Item>[]): void {
  all.forEach((one: Map<string, Weak>): void => { one.set("a", { price: -1 }); });
}
export function onlyRead(all: Map<string, Item>[], log: { count: number }): void {
  all.forEach((one: Map<string, Weak>): void => { log.count = one.size; });
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for parameter all[] of maps when it calls one.set",
		"[CP200] Contract not proven for parameter all[] of maps when it returns",
	)
}

// TestADefaultOfAGenericTypeCanBeUndefined verifies that a default value whose type parameter extends
// undefined can be undefined itself.
func TestADefaultOfAGenericTypeCanBeUndefined(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
export function same<T extends PositiveOrZeroNumber | undefined>(other: T, price: T | undefined = other): number {
  return price === undefined ? 1 : 2;
}
export function sameWrong<T extends PositiveOrZeroNumber | undefined>(
  other: T, price: PositiveOrZeroNumber | undefined = other,
): PositiveOrZeroNumber {
  return price as PositiveOrZeroNumber;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of sameWrong")
}

// TestAPatternAsksOnlyForWhatItTakes verifies that a loop asks an element for the conditions of the
// fields that the pattern of its callback takes, and for no other one, such as a tuple. A list pattern
// names no field, so the whole element is asked for.
func TestAPatternAsksOnlyForWhatItTakes(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, openTypes+`
type Shelf = { readonly price: PositiveOrZeroNumber; readonly size: readonly [PositiveOrZeroNumber, string] };
type Loose = { readonly price: number; readonly size: readonly [number, string] };
export function taken(shelves: readonly Shelf[], item: Item): void {
  shelves.forEach(({ price }: Shelf): void => { item.price = price; });
}
export function reduced(shelves: readonly Shelf[], log: { count: number }): void {
  log.count = shelves.reduce((sum: number, { price }: Shelf): number => (sum < 5 ? sum : price), 0);
}
export function takenWrong(shelves: readonly Loose[]): void {
  shelves.forEach(({ price }: Shelf): void => { price.toFixed(); });
}
export function restWrong(shelves: readonly Loose[]): number {
  return shelves.reduce((sum: number, { size, ...rest }: Shelf): number => (sum < 5 ? sum : rest.price), 0);
}
export function listed(pairs: readonly (readonly [PositiveOrZeroNumber, string])[], log: { count: number }): void {
  log.count = pairs.reduce(
    (sum: number, [first]: readonly [PositiveOrZeroNumber, string]): number => (sum < 5 ? sum : first), 0,
  );
}
export function listedWrong(pairs: readonly (readonly [number, string])[]): number {
  return pairs.reduce(
    (sum: number, [first]: readonly [PositiveOrZeroNumber, string]): number => (sum < 5 ? sum : first), 0,
  );
}
export function secondWrong(pairs: readonly (readonly [string, number])[]): number {
  return pairs.reduce(
    (sum: number, [, second]: readonly [string, PositiveOrZeroNumber]): number => (sum < 5 ? sum : second), 0,
  );
}
`)
	expectMessages(
		test,
		messages,
		"[CP100] Contract violated: argument { price }.price of the forEach callback in takenWrong",
		"[CP100] Contract violated: argument { size, ...rest }.price of the reduce callback in restWrong",
		"[CP200] Contract not proven for argument { size, ...rest }.size of the reduce callback in restWrong",
		"[CP200] Contract not proven for argument [first] of the reduce callback in listed",
		"[CP200] Contract not proven for argument [first] of the reduce callback in listedWrong",
		"[CP200] Contract not proven for argument [, second] of the reduce callback in secondWrong",
	)
}

// TestAnUndecidedArrayStaysTheSame verifies that an array in an element of an undecided result has one
// length and the same elements each time it is read, until something can have changed it.
func TestAnUndecidedArrayStaysTheSame(test *testing.T) {
	test.Parallel()

	const kept = `carts.filter((cart: Cart): boolean => { const first = cart.prices[0]; return first === 5; })[0];
  if (cart === undefined) { return 1; }`

	messages := analyzeSource(test, `
type Cart = { prices: PositiveOrZeroNumber[] };
export function length(carts: readonly Cart[]): PositiveOrZeroNumber {
  const cart = `+kept+`
  return cart.prices.length > 5 ? cart.prices.length - 5 : 1;
}
export function element(carts: readonly Cart[]): PositiveOrZeroNumber {
  const cart = `+kept+`
  return cart.prices[0] !== undefined ? cart.prices[0] : 1;
}
export function written(carts: readonly Cart[]): PositiveOrZeroNumber {
  const cart = `+kept+`
  cart.prices = [1];
  return cart.prices.length;
}
export function changedWrong(carts: readonly Cart[]): PositiveOrZeroNumber {
  const cart = `+kept+`
  if (cart.prices.length > 5) { cart.prices.pop(); return cart.prices.length - 6; }
  return 1;
}
export function otherWrong(carts: readonly Cart[]): PositiveOrZeroNumber {
  const cart = `+kept+`
  const other = carts[0];
  return cart.prices.length > 5 && other !== undefined ? other.prices.length - 6 : 1;
}
`)
	expectMessages(
		test,
		messages,
		"[CP200] Contract not proven for return value of changedWrong",
		"[CP200] Contract not proven for return value of otherWrong",
	)
}
