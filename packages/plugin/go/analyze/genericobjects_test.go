package analyze_test

import "testing"

// box declares a generic type with a field and a method.
const box = `
interface Box<Type> { value: Type; set(value: Type): void }
`

// isUnfollowed is the report of a value for an object whose type the plugin does
// not know.
func isUnfollowed() []string { return []string{unprovenCode} }

// The condition of a field that is written, or of an argument of a method, comes
// from the type of the object, however the object is reached.
func TestWrongValuesWrittenToComputedTypes(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, map[string]reportedProgram{
		"a position of a tuple under a computed key": {want: isViolated(), source: `
export function wrong(pair: [PositiveNumber, PositiveNumber], index: number): void { pair[index] = -1; }
`},
		"a position of a tuple under a key with a literal type": {want: isViolated(), source: `
export function wrong(pair: [string, PositiveNumber], index: 1): void { pair[index] = -1; }
`},
		"a field under a key of the type": {want: isViolated(), source: `
interface Item { price: PositiveNumber; size: number }
export function wrong(item: Item, key: keyof Item): void { item[key] = -1; }
`},
		"a field under any key": {want: isViolated(), source: `
export function wrong(item: { [name: string]: number; price: PositiveNumber }, key: string): void { item[key] = -1; }
`},
		"a field under a key of a type parameter": {want: isViolated(), source: `
interface Item { price: PositiveNumber; size: number }
export function wrong<Key extends keyof Item>(item: Item, key: Key): void { item[key] = -1 as Item[Key]; }
`},
		"a field of a Record": {want: isViolated(), source: `
export function wrong(prices: Record<"tea", PositiveNumber>): void { prices.tea = -1; }
`},
		"a field of a mapped type with a condition of its own": {want: isViolated(), source: `
type Priced<Type> = { [Key in keyof Type]: PositiveNumber };
interface Raw { price: number }
export function wrong(item: Priced<Raw>): void { item.price = -1; }
`},
		"a field of an element that a loop reads": {want: isViolated(), source: box + `
export function wrong(boxes: Box<PositiveNumber>[]): void { for (const box of boxes) { box.value = -1; } }
`},
		"an argument of a method of an element that a loop reads": {want: isViolated(), source: box + `
export function wrong(boxes: Box<PositiveNumber>[]): void { for (const box of boxes) { box.set(-1); } }
`},
		"an argument of a method of an element with a name": {want: isViolated(), source: box + `
export function wrong(boxes: [Box<PositiveNumber>]): void { const box = boxes[0]; box.set(-1); }
`},
		"an argument of a method of a field with a name": {want: isViolated(), source: box + `
export function wrong(holder: { box: Box<PositiveNumber> }): void { const box = holder.box; box.set(-1); }
`},
		"an argument of a method of a destructured field": {want: isViolated(), source: box + `
export function wrong({ box }: { box: Box<PositiveNumber> }): void { box.set(-1); }
`},
	})
}

func TestWrongValuesForObjectsMadeElsewhere(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"an argument of a method of a value of a Map": {want: isViolated(), source: box + `
export function wrong(boxes: Map<string, Box<PositiveNumber>>): void {
  for (const [, box] of boxes) { box.set(-1); }
}
`},
		"an argument of a method of what a Map returns": {want: isViolated(), source: box + `
export function wrong(boxes: Map<string, Box<PositiveNumber>>): void { boxes.get("tea")!.set(-1); }
`},
		"an argument of a method of an awaited object": {want: isViolated(), source: box + `
declare function load(): Promise<Box<PositiveNumber>>;
export async function wrong(): Promise<void> { const box = await load(); box.set(-1); }
`},
		"an argument of a method of a chosen object": {want: isViolated(), source: box + `
export function wrong(isFirst: boolean, first: Box<PositiveNumber>, second: Box<number>): void {
  (isFirst ? second : first).set(-1);
}
`},
		"an argument of a method of what a generic function returns": {want: isViolated(), source: box + `
declare function made<Type>(name: string): Box<Type>;
export function wrong(): void { made<PositiveNumber>("tea").set(-1); }
`},
		"an argument of a method of an object that a generic function returns again": {
			// A function without a body can also change the object it gets.
			want: append(isUndecided(), unprovenCode), source: box + `
declare function same<Type>(box: Box<Type>): Box<Type>;
export function wrong(box: Box<PositiveNumber>): void { same(box).set(-1); }
`,
		},
		"an argument of a method of a variable that gets another object": {want: isViolated(), source: box + `
export function wrong(first: Box<number>, second: Box<PositiveNumber>): void {
  let box = first;
  box = second;
  box.set(-1);
}
`},
		"a field of a mapped type of a variable that gets another object": {want: isViolated(), source: `
type Priced<Type> = { [Key in keyof Type]: PositiveNumber };
interface Raw { price: number }
export function wrong(first: Raw, second: Priced<Raw>): void {
  let item = second;
  item = first;
  item.price = -1;
}
`},
		"an argument of a method of a new object with a field": {want: isViolated(), source: `
export class Box<Type> { value?: Type; set(value: Type): number { return value === undefined ? 1 : 2; } }
export function wrong(): void { const box = new Box<PositiveNumber>(); box.set(-1); }
`},
	})
}

func TestWrongValuesOfNestedTypes(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a type that the constraint of its own field names": {want: isViolated(), source: `
interface Holder<Type extends Node[]> { readonly items: Type }
interface Node { readonly price: PositiveNumber; readonly child?: Holder<Node[]> }
export function wrong(): Node { return { price: -1 }; }
`},
		"the default of a pattern in a pattern": {want: isViolated(), source: `
export function wrong({ inner: { price } = { price: -1 } }: { inner?: { price: PositiveNumber } }): number {
  return price;
}
`},
		"a conditional type that asks for a member of every object": {want: isUndecided(), source: `
type Of<Type> = Type extends { toString(): string } ? PositiveNumber : number;
export function wrong(): Of<{ size: number }> { return -1; }
`},
		"a conditional type that infers from a member of every object": {want: isUndecided(), source: `
type Of<Type> = Type extends { valueOf: infer Method } ? PositiveNumber : number;
export function wrong(): Of<{ size: number }> { return -1; }
`},
	})
}

func TestCorrectValuesOfComputedObjects(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"an intersection with a type of the platform": `
export function name(request: Request & { user: string }): string { return request.user; }
`,
		"NonNullable of a type of the platform": `
export function method(value: NonNullable<RequestInit["method"]>): string { return value; }
`,
		"the result of a generic function whose constraint has a condition": `
function kept<Value extends PositiveNumber>(value: Value): Value { return value; }
export function one(): PositiveNumber { return kept(5) - 4; }
`,
		"a new object of a generic class, and its type after it": `
export class Box<Type> { value?: Type; set(value: Type): number { return value === undefined ? 1 : 2; } }
export function made(): void { const box = new Box<PositiveNumber>(); box.set(1); }
export function given(box: Box<PositiveNumber>): void { box.set(1); }
`,
		"a write under a computed key": `
export function filled(rows: { [key: string]: number }, names: string[], key: PositiveNumber): void {
  rows[names.length] = -1;
  rows[key] = -1;
}
`,
		"a write of a field under a key of the type": `
interface Item { price: PositiveNumber; size: number }
export function filled(item: Item, key: keyof Item, size: "size"): void { item[key] = 1; item[size] = -1; }
`,
		"what is made from a number with a condition": `
interface Box<Type> { value: Type; set(value: Type): void }
declare function boxed<Type>(value: Type): Box<Type>;
export function reset(price: PositiveNumber): void { const box = boxed(price); box.value = 0; box.set(-1); }
`,
		"a method of a generic type called on this": `
export class Box<Type> {
  set(value: Type): number { return value === undefined ? 1 : 2; }
  reset(value: Type): number { return this.set(value); }
}
`,
		"a method of a generic type without a condition": `
interface Box<Type> { value: Type; set(value: Type): void }
export function filled(boxes: Map<string, Box<number>>): void { for (const [, box] of boxes) { box.set(-1); } }
`,
	})
}
