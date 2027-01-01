package analyze_test

import "testing"

// isUnfollowedTwice: the type is not followed, and so the value of it is not
// either.
func isUnfollowedTwice() []string { return append(isUnfollowed(), isUnfollowed()...) }

const pricedItem = `
interface Item { price: PositiveNumber; label: string }
function makeItem(price: PositiveNumber): Item { return { price, label: "a" }; }
`

// A constant without a type has that of what it is made of. The checker does
// not know the contract any more, so the plugin follows the value, and says so where it cannot.
func TestTheTypeOfAValueWithoutAWrittenType(test *testing.T) {
	test.Parallel()

	programs := map[string]reportedProgram{}

	for name, declared := range map[string]string{
		"what a function returns":         "const sample = makeItem(1);",
		"a name taken out of an object":   "const { sample } = { sample: makeItem(1) };",
		"a function in a constant":        "const make = (): Item => makeItem(1); const sample = make();",
		"what a type assertion says":      "const sample = JSON.parse(\"{}\") as Item;",
		"another constant without a type": "const first = makeItem(1); const sample = first;",
	} {
		programs[name] = reportedProgram{want: isViolated(), source: pricedItem + declared +
			"\nexport function wrong(): typeof sample { return { price: -1, label: \"a\" }; }\n"}
	}

	for name, declared := range map[string]string{
		"a field of what it returns":   "const made = makeItem(1); const sample = { ...made, price: made.price };",
		"an object with a short field": "const price = makeItem(1).price; const sample = { price, label: \"a\" };",
	} {
		programs[name] = reportedProgram{want: isUnfollowedTwice(), source: pricedItem + declared +
			"\nexport function wrong(): typeof sample { return { price: -1, label: \"a\" }; }\n"}
	}

	programs["the variable of a loop"] = reportedProgram{want: isViolated(), source: pricedItem + `
export function wrong(items: Item[]): void {
  for (const sample of items) {
    const change = (): typeof sample => ({ price: -1, label: sample.label });
    change();
  }
}
`}
	programs["the instance of a generic class"] = reportedProgram{want: isUnfollowedTwice(), source: `
export class Shelf<Label> { price: PositiveNumber = 1; label?: Label; }
export function wrong(): InstanceType<typeof Shelf> { return { price: -1 }; }
`}
	expectWrongPrograms(test, programs)
}

func TestCorrectTypesOfValues(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a constant without a contract": pricedItem + `
const routes = { home: "/", shop: "/shop" } as const;
export function home(): (typeof routes)["home"] { return "/"; }
`,
		"a constant from a function that only takes a contract": `
function label(price: PositiveNumber): string { return String(price); }
const sample = label(1);
export function other(): typeof sample { return "b"; }
`,
		"a constant that holds a function": pricedItem + `
const actions = { make: (): Item => makeItem(1), size: 1 };
export function size(): (typeof actions)["size"] { return 2; }
`,
		"a set beside a get with a computed name": `
export interface Tagged { get [Symbol.toStringTag](): string; set label(value: string); }
export interface Priced { get ["price"](): PositiveNumber; set ["price"](value: PositiveNumber); }
export function tag(value: Tagged): string { return value[Symbol.toStringTag]; }
export function price(value: Priced): PositiveNumber { return value.price; }
`,
		"the key of a field with a computed number": `
interface Sizes { [5]: PositiveNumber }
export function key(): keyof Sizes { return 5; }
`,
	})
}

// globalValue is a variable whose type names all global variables again, as window and self do.
const globalValue = `
declare global {
  var limit: PositiveNumber;
  var view: Page & typeof globalThis;
  interface Page { width: number }
}
`

// The type of such a variable is a part of itself. The analysis ends all the same, and a write
// through it is not let through.
func TestAValueWhoseTypeNamesItself(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a write under such a type": {want: isViolated(), source: globalValue + `
export function wrong(): void { view.limit = -1; }
`},
	})
	expectCorrectPrograms(test, map[string]string{
		"a field without a condition": globalValue + `
export function width(): number { return view.width; }
`,
	})
}
