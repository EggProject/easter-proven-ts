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
	expectWrongPrograms(test, map[string]reportedProgram{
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
			want: isViolated(), source: box + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>, key: "value"): void {
  let item = first;
  item = second;
  item[key] = -1;
}
`,
		},
		"an element of a field of a variable that gets another object": {want: isViolated(), source: `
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
	expectWrongPrograms(test, map[string]reportedProgram{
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

// Nothing written at the call or the write says what the type parameter stands
// for: the plugin finds it, or reports that it does not know it.
func TestWrongValuesOfInheritedMembers(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"an argument of an inherited constructor": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> {}
export function wrong(): number { const box = new PriceBox(-1); return box.value; }
`},
		"an argument of an inherited constructor of a class with type parameters of its own": {
			want: isViolated(), source: boxClass + `
export class Two<First, Second> extends Box<Second> { first?: First; }
export function wrong(): number { const box = new Two<number, PositiveNumber>(-1); return box.value; }
`,
		},
		"an argument of the constructor behind the class that is extended": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> {}
export class TeaBox extends PriceBox { constructor() { super(-1); } }
`},
		"an inherited field of this": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> { lower(): void { this.value = -1; } }
`},
		"an inherited field of this under a computed key": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> { lower(key: "value"): void { this[key] = -1; } }
`},
		"an argument of an inherited method of this": {want: isViolated(), source: boxClass + `
export class PriceBox extends Box<PositiveNumber> { lower(): number { return this.set(-1); } }
`},
	})
}

func TestWrongValuesOfFunctionsWithATypeOfTheirOwn(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"an argument of a parameter of a generic function type": {want: isViolated(), source: `
type Setter<Type> = (value: Type) => void;
export function wrong(set: Setter<PositiveNumber>): void { set(-1); }
`},
		"an argument of a method that is taken out of an object": {want: isViolated(), source: `
interface Box<Type> { set: (value: Type) => void }
export function wrong(box: Box<PositiveNumber>): void { const { set } = box; set(-1); }
`},
		"an argument of a function that a generic function returns": {want: isViolated(), source: `
declare function setter<Type>(): (value: Type) => void;
export function wrong(): void { setter<PositiveNumber>()(-1); }
`},
		"an argument of an interface with a call signature": {want: isUndecided(), source: `
interface Setter<Type> { (value: Type): void }
export function wrong(set: Setter<PositiveNumber>): void { set(-1); }
`},
	})
}

func TestWrongValuesOfArraysOfThePlatform(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a field under a computed key of what concat returns": {want: isViolated(), source: `
interface Item { price: PositiveNumber; size: number }
export function wrong(items: Item[], more: Item[], key: keyof Item): void {
  const item = items.concat(more)[0]!;
  item[key] = -1;
}
`},
		"a field under a computed key of what a WeakMap returns": {
			want: []string{unprovenCode, violatedCode, unprovenCode}, source: `
interface Item { price: PositiveNumber; size: number }
export function wrong(items: WeakMap<object, Item>, owner: object, key: keyof Item): void {
  items.get(owner)![key] = -1;
}
`,
		},
		"a field of an object made from what concat returns": {
			want: append(isViolated(), isUndecided()...), source: endSign + "box.value in wrong\n" + `
interface Item { price: PositiveNumber }
interface Box<Type> { value: Type }
declare function boxed<Type>(value: Type): Box<Type>;
export function wrong(items: Item[], more: Item[]): void {
  const box = boxed(items.concat(more));
  box.value = [{ price: -1 }];
}
`,
		},
		"a field that a mapped type of a narrowed union has": {want: isUnfollowed(), source: `
type Shape<Size> = { kind: "circle"; size: Size } | { kind: "point"; size: number };
export function wrong(shape: Shape<PositiveNumber>): void { if (shape.kind === "circle") { shape.size = -1; } }
`},
	})
}

func TestCorrectValuesOfNarrowedTypes(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a field of a narrowed union": `
type Shape = { kind: "circle"; size: PositiveNumber } | { kind: "point"; size: number };
export function reset(shape: Shape): void { if (shape.kind === "point") { shape.size = 0; } }
`,
		"a field of a narrowed union of a generic type": `
type Shape<Size> = { kind: "circle"; size: Size } | { kind: "point"; size: number };
export function reset(shape: Shape<PositiveNumber>): void { if (shape.kind === "point") { shape.size = 0; } }
`,
		"a tuple whose elements have undefined, without optional elements": `
export function show(pair: Required<[PositiveNumber | undefined, number]>): number { return pair.length; }
`,
		"a copy that a generic class makes of itself": boxClass + `
export class CopiedBox<Type> {
  constructor(public value: Type) {}
  copy(): CopiedBox<Type> { return new CopiedBox<Type>(this.value); }
  other(): Box<Type> { return new Box(this.value); }
}
`,
		"a local function of a generic function": `
export function kept<Type>(value: Type): number {
  const isKept = (one: Type): boolean => one === value;
  function count(one: Type): number { return isKept(one) ? 1 : 0; }
  return count(value);
}
`,
		"an inherited constructor": boxClass + `
export class PriceBox extends Box<PositiveNumber> {}
export function made(): void { const box = new PriceBox(1); box.set(2); }
`,
	})
}

func TestWrongValuesOfAccessorsAndFields(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a write to an accessor": {want: isViolated(), source: `
interface Item { get price(): PositiveNumber; set price(value: PositiveNumber) }
export function wrong(item: Item): PositiveNumber { item.price = -1; return 1; }
`},
		"a property with only a set": {want: isUndecided(), source: `
interface Sink { set price(value: PositiveNumber) }
export function wrong(): Sink { return { price: -1 }; }
`},
		"a write under any key to fields of several types": {want: isViolated(), source: `
export function wrong(item: { [name: string]: string | number; label: string; price: PositiveNumber }): void {
  item["pri" + "ce"] = -1;
}
`},
		"a function that needs more arguments than are given": {want: isViolated(), source: `
type Result<Type> = Type extends () => unknown ? number : PositiveNumber;
export function wrong(): Result<(price: number) => void> { return -1; }
`},
		"a default of a type parameter that is not written": {want: isUnfollowed(), source: `
interface Box<Type> { value: Type }
declare function make<Type = PositiveNumber>(): Box<Type>;
export function wrong(): void { const box = make(); box.value = -1; }
`},
		"a copy of an object with more members than are known": {want: isUnfollowed(), source: `
interface Local extends Event { name: string }
export function wrong(local: Local): number {
  const copy: { timeStamp?: PositiveNumber } = { ...local };
  return copy.timeStamp ?? 0;
}
`},
	})
}

func TestCorrectValuesOfSharedTypes(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a call through a field with a type that contains itself": `
type Handler = ((price: PositiveNumber) => void) | readonly Handler[];
interface Route { handler: Handler }
export function run(route: Route): void { if (typeof route.handler === "function") { route.handler(1); } }
`,
		"a write under any key to fields without a condition": `
export function named(item: { [name: string]: string | number; label: string; size: number }, key: string): void {
  item[key] = -1;
}
`,
		"an object whose type arguments differ from the default": `
export class Box<Type = PositiveNumber> { constructor(public value: Type) {} }
export function made(): number { const box = new Box(-1); return box.value; }
`,
	})
}

// A type that adds nothing to a named one is the named one: its name is that of the
// check in the emitted code.
func TestATypeKeepsItsName(test *testing.T) {
	test.Parallel()

	messages := analyzeComputedTypes(test, `
type Size = "small" | "large";
type Both = { first: PositiveNumber } & { second: PositiveNumber };
export function changed(size: Size | never, both: Both & {}, other: Both & unknown): void {}
export function wrong(): Both { return { first: -1, second: 1 }; }
`)
	if len(messages) == settings.EmptyLength {
		test.Fatal("no report")
	}

	for _, message := range messages {
		if strings.Contains(message, "Both &") {
			test.Error(message)
		}
	}
}
