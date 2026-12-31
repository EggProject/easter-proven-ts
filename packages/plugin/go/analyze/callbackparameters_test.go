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
