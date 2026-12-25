package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// boxClass is a generic class with a field, a method, and a static method.
const boxClass = `
export class Box<Type> {
  constructor(public value: Type) {}
  set(value: Type): number { return value === undefined ? 1 : 2; }
  static of<Other>(value: Other): number { return value === undefined ? 1 : 2; }
}
`

// The object can be this, the class it extends or one that is not followed: a
// wrong value does not pass for that.
func TestWrongValuesInsideOfAClass(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]wrongProgram{
		"a field of this under a computed key": {want: isViolated(), source: `
export class Item { price: PositiveNumber = 1; lower(key: "price"): void { this[key] = -1; } }
`},
		"a field under a computed key of a variable that gets another object": {want: isViolated(), source: `
interface Item { price: PositiveNumber }
export function wrong(first: Item, second: Item, key: keyof Item): void {
  let item = first;
  item = second;
  item[key] = -1;
}
`},
		"a field of a generic type under a computed key of a variable that gets another object": {
			want: isUnfollowed(), source: box + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>, key: "value"): void {
  let item = first;
  item = second;
  item[key] = -1;
}
`,
		},
		"an element of a field of a variable that gets another object": {want: isUnfollowed(), source: `
interface Basket<Type> { items: Type[] }
export function wrong(basket: Basket<PositiveNumber>): void { let held = basket; held.items.push(-1); }
`},
		"an argument of a method of the class that is extended": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> { lower(): number { return super.set(-1); } }
`},
		"an argument of the constructor of a generic class": {want: isViolated(), source: boxClass + `
export function wrong(): number { const box = new Box<PositiveNumber>(-1); return box.value; }
`},
		"an argument of the constructor of the class that is extended": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> { constructor() { super(-1); } }
`},
		"an argument of a function in a field": {want: isViolated(), source: `
export class Box<Type> { set = (value: Type): number => value === undefined ? 1 : 2; }
export function wrong(box: Box<PositiveNumber>): number { return box.set(-1); }
`},
	})
}

func TestWrongValuesOfVoid(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]wrongProgram{
		"a generic type used with void and with undefined": {want: isViolated(), source: `
type Of<Type> = Type extends undefined ? PositiveNumber : number;
export function first(): Of<void> { return -1; }
export function wrong(): Of<undefined> { return -1; }
`},
		"an alias of void": {want: isViolated(), source: `
type Nothing = void;
type Of<Type> = Type extends undefined ? number : PositiveNumber;
export function wrong(): Of<Nothing> { return -1; }
`},
	})
}

func TestWrongValuesAfterAWrite(test *testing.T) {
	test.Parallel()

	for name, source := range map[string]string{
		"an accessor that is written": `
interface Item { get price(): number; set price(value: number) }
export function wrong(item: Item): PositiveNumber {
  if (item.price === 1) { item.price = 2; if (item.price === 2) { return -1; } }
  return 1;
}
`,
		"a field that a type with optional fields removes": `
interface Item { price: PositiveNumber }
export function wrong(item: Item): PositiveNumber {
  const view: Partial<Item> = item;
  view.price = undefined;
  return item.price;
}
`,
		"an element that an array with undefined removes": `
export function wrong(prices: PositiveNumber[]): PositiveNumber {
  const view: (PositiveNumber | undefined)[] = prices;
  view[0] = undefined;
  const [first] = prices;
  return first === undefined ? 1 : prices[0]!;
}
`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if messages := analyzeComputedTypes(test, source); len(messages) == settings.EmptyLength {
				test.Errorf("no report of %s", strings.TrimSpace(source))
			}
		})
	}
}

// The compiler says that these programs are wrong, after the plugin has read them.
func TestTypesThatNeedThemselvesEnd(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		`interface Item { next: Item; price: PositiveNumber }
export function wrong(): void { const item = item.next; item.price = 1; }`,
		`interface Item { children: Item[]; price: PositiveNumber }
export function wrong(): void { for (const item of item.children) { item.price = 1; } }`,
	} {
		if messages := analyzeComputedTypes(test, source); len(messages) == settings.EmptyLength {
			test.Errorf("no report of %s", source)
		}
	}
}

func TestCorrectValuesInsideOfAClass(test *testing.T) {
	test.Parallel()

	const linksOfAChain = 40

	chain := strings.Repeat(".add(1)", linksOfAChain)

	expectCorrectPrograms(test, map[string]string{
		"a static method of a generic class": boxClass + `
export function made(): number { return Box.of(5); }
`,
		"a method of the class that is extended": boxClass + `
export class NumberBox extends Box<number> { set(value: number): number { return super.set(value); } }
export class SameBox<Type> extends Box<Type> { set(value: Type): number { return super.set(value); } }
`,
		"a function in a field of a generic class": `
export class Box<Type> { set = (value: Type): number => value === undefined ? 1 : 2; }
export function filled(box: Box<number>): number { return box.set(-1); }
`,
		"a default value that can be undefined": `
declare function fallback(): PositiveNumber | undefined;
export function show({ limit = fallback() }: { limit?: PositiveNumber }): number { return limit === undefined ? 1 : 2; }
`,
		"a long chain of calls": `
interface Builder<Type> { add(value: Type): Builder<Type> }
export function filled(builder: Builder<PositiveNumber>): void { builder` + chain + `; }
`,
	})
}
