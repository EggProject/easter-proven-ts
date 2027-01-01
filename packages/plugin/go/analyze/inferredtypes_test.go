package analyze_test

import "testing"

// itemOfRaw is an item with a condition, and one whose condition comes from a mapped type.
const itemOfRaw = `
interface Item { price: PositiveNumber; take(value: PositiveNumber): void }
interface Raw { price: number }
type Strict = { [Key in keyof Raw]: PositiveNumber };
interface Loose { price: number; name: string }
interface Weak { price: number; take(value: PositiveNumber): void }
interface Wrapper<Type> { inner: Type }
`

// violated are the programs whose one wrong write is CP100, by their names.
func violated(declarations string, sources map[string]string) map[string]reportedProgram {
	programs := map[string]reportedProgram{}
	for name, source := range sources {
		programs[name] = reportedProgram{want: isViolated(), source: declarations + source}
	}

	return programs
}

// TypeScript infers the type of a literal, of a list and of the result of a generic
// function. What stands in it keeps its conditions.
func TestWrongValuesOfInferredTypes(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, violated(itemOfRaw, map[string]string{
		"an element of a list without a type": `
export function wrong(item: Item): void { const list = [item]; for (const one of list) { one.price = -1; } }
`,
		"an element of a list from a spread": `
export function wrong(items: Item[]): void { for (const one of [...items]) { one.price = -1; } }
`,
		"a field of an object without a type": `
export function wrong(item: Item): void { const holder = { inner: item }; holder.inner.price = -1; }
`,
		"a field that can be null": `
export function wrong(item: Item, some: boolean): void {
  const holder = { inner: some ? item : null };
  holder.inner!.price = -1;
}
`,
		"an element of what map gives": `
export function wrong(items: Item[]): void {
  for (const one of items.map((item: Item): Item => item)) { one.price = -1; }
}
`,
		"an element of a new Set": `
export function wrong(item: Item): void { for (const one of new Set([item])) { one.price = -1; } }
`,
		"a value of a new Map": `
export function wrong(item: Item): void {
  for (const one of new Map([["first", item]]).values()) { one.price = -1; }
}
`,
	}))
}

// Nothing is known of how many elements these calls give, so the write into an element is
// undecided and not disproved.
func TestWrongValuesOfUncountedLists(test *testing.T) {
	test.Parallel()

	programs := map[string]reportedProgram{}
	for name, source := range map[string]string{
		"an element of what concat gives": `
export function wrong(items: Item[]): void { for (const one of items.concat(items)) { one.price = -1; } }
`,
		"an element of what flat gives": `
export function wrong(items: Item[][]): void { for (const one of items.flat()) { one.price = -1; } }
`,
		"an element of what flatMap gives": `
export function wrong(items: Item[]): void {
  for (const one of items.flatMap((item: Item): Item[] => [item])) { one.price = -1; }
}
`,
	} {
		programs[name] = reportedProgram{source: itemOfRaw + source, want: []string{unprovenCode}}
	}

	expectWrongPrograms(test, programs)
}

// The same holds for what a generic function or class, a method or a copy gives.
func TestWrongValuesOfInferredObjects(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, violated(itemOfRaw, map[string]string{
		"the result of a generic function": `
function same<Type>(value: Type): Type { return value; }
export function wrong(item: Item): void { same(item).price = -1; }
`,
		"what the callback of a generic function returns": `
declare function run<Type>(make: () => Type): Type;
declare function made(): Item;
export function wrong(): void { run((): Item => made()).price = -1; }
`,
		"a new object of a generic class": `
class Cell<Type> { constructor(readonly inner: Type) {} }
export function wrong(item: Item): void { new Cell(item).inner.price = -1; }
`,
		"a method in a constant": `
interface Box<Type> { put(value: Type): void }
export function wrong(box: Box<PositiveNumber>): void { const put = box.put; put(-1); }
`,
		"a copy of an intersection with a mapped type": `
export function wrong(item: Strict & Loose): void { const copy = { ...item }; copy.price = -1; }
`,
		"a copy of an intersection with a mapped type and of other objects": `
export function wrong(item: Strict & Loose, part: { size?: number }): void {
  const extra = { ...part };
  const copy = { ...item, ...extra, ...extra };
  copy.price = -1;
}
`,
		"a field that two copied objects have": `
export function wrong(item: Item, part: { price?: number }): void {
  const copy = { ...item, ...part };
  copy.price = -1;
}
`,
		"a member of a union with a mapped type": `
export function wrong(item: Strict | Loose): void { item.price = -1; }
`,
		"a value of a method whose type parameter is bound by that of its object": `
interface Box<Type> { put<Kind extends Type>(value: Kind): void }
export function wrong(box: Box<PositiveNumber>): void { box.put(-1); }
`,
	}))
}

// A function that passes an object on can change it, so its own value is not proven after
// the wrong write either.
func TestWrongValuesOfPassedObjects(test *testing.T) {
	test.Parallel()

	programs := violated(itemOfRaw, map[string]string{
		"what a generic function makes of a literal": `
function wrapped<Type>(inner: Type): Wrapper<Type> { return { inner }; }
export function wrong(item: Item): void { wrapped({ item }).inner.item.price = -1; }
`,
		"what a generic function takes out of an object": `
declare function unwrapped<Type>(wrapper: Wrapper<Type>): Type;
export function wrong(wrapper: Wrapper<Item>): void { unwrapped(wrapper).price = -1; }
`,
		"what a generic function takes out of a value or a list": `
declare function first<Type>(from: Type | Type[]): Type;
export function wrong(item: Item): void { first([item]).price = -1; }
`,
		"one of two values of a generic function": `
declare function either<Type>(first: Type, second: Type): Type;
export function wrong(item: Item, weak: Weak): void { either(weak, item).price = -1; }
`,
	})
	for name, program := range programs {
		program.want = append(program.want, unprovenCode)
		programs[name] = program
	}

	expectWrongPrograms(test, programs)
}

// The same objects without a condition take every value.
func TestCorrectValuesOfInferredTypes(test *testing.T) {
	test.Parallel()

	const declarations = `
interface Box<Type> { value: Type; put(value: Type): void }
interface Wrapper<Type> { inner: Type }
function same<Type>(value: Type): Type { return value; }
function wrapped<Type>(inner: Type): Wrapper<Type> { return { inner }; }
class Cell<Type> { constructor(readonly inner: Type) {} }
`

	expectCorrectPrograms(test, map[string]string{
		"lists of objects without a condition": declarations + `
export function lists(box: Box<number>, boxes: Box<number>[], nested: Box<number>[][]): void {
  for (const one of [box]) { one.value = -1; }
  for (const one of boxes.concat(boxes, box)) { one.value = -1; }
  for (const one of nested.flat()) { one.value = -1; }
  for (const one of new Set([box])) { one.value = -1; }
  for (const one of new Map([["first", box]]).values()) { one.value = -1; }
}
`,
		"objects without a condition from a generic function or class": declarations + `
export function made(box: Box<number>, copy: Partial<{ size: number }>): void {
  same(box).value = -1;
  wrapped({ box }).inner.box.value = -1;
  new Cell(box).inner.value = -1;
  const clone = structuredClone(copy);
  clone.size = -1;
}
`,
		"an object without a condition under a key of a Record": declarations + `
export function named(boxes: Record<string, Box<number>>, key: string): void {
  const box = boxes[key];
  if (box !== undefined) { box.value = -1; }
}
`,
		"an awaited object and a method in a constant": endSign +
			"awaited goes on after this await\n" + declarations + `
export async function awaited(loading: Promise<Box<number>>): Promise<void> {
  const box = await loading;
  box.value = -1;
}
export function called(box: Box<number>): void { const put = box.put; put(-1); }
`,
		"a right value for an object from a generic function": declarations + `
interface Item { price?: PositiveNumber }
export function kept(item: Required<Item>, price: PositiveNumber): void { same(item).price = price; }
`,
		"what the types of a declaration say": `
interface Item { price: PositiveNumber }
interface Wrapper<Type> { inner: Type }
type Unwrapped<Type> = Type extends Wrapper<infer Inner> ? Inner : never;
type Settled<Type> = Type extends Promise<infer Value> ? Value : never;
export function unwrapped(): Unwrapped<Wrapper<Item>> { return { price: 1 }; }
export function settled(): Settled<Promise<Item>> { return { price: 1 }; }
export function awaited(item: Awaited<Promise<Item>>): PositiveNumber { return item.price; }
export function awaitedTwice(): Awaited<Promise<Promise<Item>>> { return { price: 1 }; }
`,
	})
}

func TestWrongValuesOfInferredPlaces(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, violated(itemOfRaw+`
type Unwrapped<Type> = Type extends Wrapper<infer Inner> ? Inner : never;
`, map[string]string{
		"the type argument of an interface": `
export function wrong(): Unwrapped<Wrapper<Raw & Strict>> { return { price: -1 }; }
`,
		"the type argument of an alias of an interface": `
type Shelf<Type> = Wrapper<Type>;
export function wrong(): Unwrapped<Shelf<PositiveNumber>> { return -1; }
`,
		"the value of a Promise": `
export function wrong(): Awaited<Promise<PositiveNumber>> { return -1; }
`,
		"the value of a Promise of a Promise": `
export function wrong(): Awaited<Promise<Promise<Strict>>> { return { price: -1 }; }
`,
		"a parameter that is awaited in its type": `
export function wrong(item: Awaited<Promise<Item>>): void { item.price = -1; }
`,
	}))
}
