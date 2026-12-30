package analyze_test

import "testing"

const (
	// listHolders are generic functions that give a list back.
	listHolders = `
interface Holder<Type> { inner: Type }
function same<Type>(value: Type): Type { return value; }
function hold<Type>(inner: Type): Holder<Type> { return { inner }; }
`
	// eitherParent has a list and a price in one of two objects.
	eitherParent = `
type First = { child: { kind: "first"; list: PositiveNumber[]; price: PositiveNumber } };
type Second = { child: { kind: "second"; list: PositiveNumber[]; price: PositiveNumber } };
type Loose = { child: { kind: "loose"; list: number[]; price: number } };
`
)

// A list keeps the condition of its elements where only TypeScript infers its type, for
// each way to change it.
func TestWrongValuesOfInferredLists(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, violated(listHolders, map[string]string{
		"an element of what a generic function returns": `
export function wrong(items: PositiveNumber[]): void { same(items)[0] = -1; }
`,
		"push into what a generic function returns": `
export function wrong(items: PositiveNumber[]): void { same(items).push(-1); }
`,
		"unshift into a constant": `
export function wrong(items: PositiveNumber[]): void { const list = same(items); list.unshift(-1); }
`,
		"splice into the field of a generic object": `
export function wrong(items: PositiveNumber[]): void { hold(items).inner.splice(0, 1, -1); }
`,
		"a tuple that is filled": `
export function wrong(items: [PositiveNumber, number]): void { same(items).fill(-1); }
`,
		"a value under a key": `
export function wrong(prices: Record<"tea", PositiveNumber>): void { const list = same(prices); list["tea"] = -1; }
`,
		"a list with one more field": `
export function wrong(items: PositiveNumber[] & { readonly label: string }): void { items.push(-1); }
`,
		"a list after an object in an intersection": `
export function wrong(items: { readonly label: string } & PositiveNumber[]): void { items.fill(-1); }
`,
		"one of two lists": `
export function wrong(items: PositiveNumber[] | number[]): void { items.push(-1); }
`,
	}))
}

// What is written into a field of one of several objects has to be of the type of each.
func TestWrongValuesInOneOfSeveralObjects(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, violated(eitherParent, map[string]string{
		"a price": `
export function wrong(either: First | Second): void { either.child.price = -1; }
`,
		"a price through a constant": `
export function wrong(either: First | Second): void { const child = either.child; child.price = -1; }
`,
		"an element of a list": `
export function wrong(either: First | Second): void { either.child.list.push(-1); }
`,
		"an element of a list of which one type has no condition": `
export function wrong(either: First | Loose): void { either.child.list.push(-1); }
`,
		"an object in one of two lists": `
export function wrong(either: First[] | Second[]): void { either[0]!.child.price = -1; }
`,
		"a variable that gets a stricter object": `
export function wrong(loose: { price: number }, strict: { price: PositiveNumber }): void {
  let one = loose;
  one = strict;
  one.price = -1;
}
`,
		"the key of an enum with one member": `
enum Slot { Last = 1 }
interface Row { 0: PositiveNumber; 1: number }
export function wrong(row: Row, slot: Slot): void { row[slot] = -1; }
`,
	}))
}

// A list under a pattern has a type at each place, so only the first value is wrong here.
func TestWrongValueAtOnePlaceOfAList(test *testing.T) {
	test.Parallel()
	expectMessages(test, analyzeComputedTypes(test, eitherParent+`
export function wrong(strict: First, loose: Loose): void {
  const [first, second] = [strict.child, loose.child];
  second.price = -1;
  first.price = -1;
}
`), violatedCode, unprovenCode, unprovenCode)
}

func TestWrongValueWhereOneObjectHasNoCondition(test *testing.T) {
	test.Parallel()
	expectMessages(test, analyzeComputedTypes(test, eitherParent+`
export function wrong(either: Loose | First): void { either.child.price = -1; }
`), violatedCode, unprovenCode)
}

func TestCorrectValuesInLists(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a list without a condition": listHolders + `
export function changed(items: number[]): void { same(items).push(-1); hold(items).inner[0] = -1; }
`,
		"a right value": listHolders + `
export function changed(items: PositiveNumber[]): void { same(items).push(1); hold(items).inner[0] = 1; }
`,
		"the last of a tuple without a condition": listHolders + `
export function changed(items: [PositiveNumber, number]): void { same(items)[1] = -1; }
`,
		"an object literal in a variable": listHolders + `
interface Box<Type> { value: Type; set(value: Type): void }
export function changed(held: Box<number>): void { let pair = { held }; pair.held.set(-1); pair.held.value = -1; }
`,
		"an object literal in a variable that gets another one": endSign + `end of the while loop in changed
export function changed(items: PositiveNumber[]): void {
  let state = { items, index: 0 };
  while (state.index < 3) { state = { items: state.items, index: state.index + 1 }; }
  state.items[0] = 1;
}
`,
		"what two promises give": `
type Settled<Type> = { value: Awaited<Type> };
export function first(item: Settled<Promise<string>>): string { return item.value; }
export function second(item: Settled<Promise<boolean>>): boolean { return item.value; }
`,
		"a field that is optional in one of two types": `
type Merged = { price?: PositiveNumber } & { price: PositiveNumber | undefined };
export function changed(item: Merged): void { item.price = 1; item.price = undefined; }
`,
		"the member of an enum as a key": `
enum Slot { Last = 1 }
interface Row { 0: PositiveNumber; 1: number }
export function changed(row: Row): void { row[Slot.Last] = -1; }
`,
	})
}

// The plugin does not read the types URL and Headers, so it does not know whether they
// are the same one.
func TestTypeArgumentsThatAreNotReadAreUndecided(test *testing.T) {
	test.Parallel()

	const declarations = `
interface Pair<Tag, Value> { tag: Tag; value: Value }
interface Left { left: string }
interface Right { right: string }
type Chosen<First, Second> = Pair<First, number> extends Pair<Second, infer Value> ? number : PositiveNumber;
`

	expectWrongPrograms(test, map[string]reportedProgram{
		"two types of the standard library": {want: isViolated(), source: declarations + `
export function wrong(): Chosen<Promise<string>, Promise<number>> { return -1; }
`},
		"two types of the standard library in an array": {want: isViolated(), source: declarations + `
export function wrong(): Chosen<Promise<string>[], Promise<number>[]> { return -1; }
`},
		"two types of the standard library in an object": {want: isViolated(), source: declarations + `
export function wrong(): Chosen<{ tag: URL }, { tag: Headers }> { return -1; }
`},
		"two interfaces": {want: isViolated(), source: declarations + `
export function wrong(): Chosen<Left, Right> { return -1; }
`},
	})
}
