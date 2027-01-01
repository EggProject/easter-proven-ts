package analyze_test

import "testing"

// reportedProgram has a value that breaks a condition, and want what is reported.
type reportedProgram struct {
	source string
	want   []string
}

func analyzeComputedTypes(test *testing.T, source string) []string {
	test.Helper()

	const importOfContracts = "import type { PositiveNumber } from \"@easter-proven-ts/types\";"

	return analyzePackages(test, temporaryProject{
		files: map[string]string{mainModule: importOfContracts + source + "export type Used = PositiveNumber;\n"},
		links: nil, options: nil, roots: nil, exclude: nil,
	})
}

// expectWrongPrograms expects the messages of each program, and those about the end that it
// names in front of its code.
func expectWrongPrograms(test *testing.T, programs map[string]reportedProgram) {
	test.Helper()

	for name, one := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			cut := cutLines(one.source, endSign)
			expectValuesAndEnds(test, analyzeComputedTypes(test, cut.program), one.want, cut.texts)
		})
	}
}

// expectCorrectPrograms expects no message but those about the end that a program names in front
// of its code.
func expectCorrectPrograms(test *testing.T, programs map[string]string) {
	test.Helper()

	for name, source := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			cut := cutLines(source, endSign)
			expectMessages(test, analyzeComputedTypes(test, cut.program), cut.texts...)
		})
	}
}

// isViolated is the report of a value that breaks its condition.
func isViolated() []string { return []string{violatedCode} }

// isUndecided are the reports of a returned value whose type the plugin cannot
// work out: one for the type and one for the value.
func isUndecided() []string { return []string{unprovenCode, unprovenCode} }

// unprovenCode begins the report of something that is not proven.
const unprovenCode = "[CP200]"

// violatedCode begins the report of something that can be wrong.
const violatedCode = "[CP100]"

// The declaration of a field or a method names a type parameter, and only the
// type of the object says what it stands for.
func TestWrongValuesOfGenericTypes(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"the argument of a method of a generic type": {want: isViolated(), source: `
interface Box<Type> { value: Type; set(value: Type): void; list: Type[] }
export function wrong(box: Box<PositiveNumber>): void { box.set(-1); }
`},
		"an element added to a field of a generic type": {want: isViolated(), source: `
interface Box<Type> { value: Type; set(value: Type): void; list: Type[] }
export function wrong(box: Box<PositiveNumber>): void { box.list.push(-1); }
`},
		"an array written to a field of a generic type": {want: isViolated(), source: `
interface Box<Type> { value: Type; set(value: Type): void; list: Type[] }
export function wrong(box: Box<PositiveNumber>): void { box.list = [-1]; }
`},
		"a field of a generic type written by its name as text": {want: isViolated(), source: `
interface Box<Type> { value: Type; set(value: Type): void; list: Type[] }
export function wrong(box: Box<PositiveNumber>): void { box["value"] = -1; }
`},
		"a field of a generic type with a constraint": {want: isViolated(), source: `
interface Box<Type extends number> { value: Type }
export function wrong(box: Box<PositiveNumber>): void { box.value = -1; }
`},
		"a type argument without the condition of the constraint": {want: isViolated(), source: `
function same<Type extends PositiveNumber>(value: Type): PositiveNumber { return value; }
export function wrong(): PositiveNumber { return same<number>(-1); }
`},
		"what an overloaded method returns": {want: isUndecided(), source: `
class Shop {
  price(of: string): PositiveNumber;
  price(of: number): PositiveNumber;
  price(of: unknown): PositiveNumber { return of === 1 ? 1 : 2; }
}
export function wrong(): ReturnType<Shop["price"]> { return -1; }
`},
		"the argument of a method of what new makes": {want: isViolated(), source: `
class Box<Type> { set(value: Type): number { return value === undefined ? 1 : 2; } }
export function wrong(): void { const box = new Box<PositiveNumber>(); box.set(-1); }
`},
		"overloads of an interface with two declarations": {want: isUndecided(), source: `
interface Shop { price(of: string): PositiveNumber }
interface Shop { price(of: number): number }
export function wrong(): ReturnType<Shop["price"]> { return -1; }
`},
	})
}

// A conditional type takes one of two types that are the same for the checker, so
// only the comparison of the plugin decides which condition holds.
func TestWrongBranchesByFields(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"an object without a field that is optional in a type of only such fields": {want: isViolated(), source: `
interface Item { size: number }
type Of<Type> = Type extends { name?: string } ? number : PositiveNumber;
export function wrong(): Of<Item> { return -1; }
`},
		"a field that can be undefined and an optional one": {want: isViolated(), source: `
type Of<Type> = Type extends { size?: number } ? PositiveNumber : number;
export function wrong(): Of<{ size: number | undefined }> { return -1; }
`},
		"a private field": {want: isViolated(), source: `
class Item { private size: number = 1; sizeOf(): number { return this.size; } }
type Of<Type> = Type extends { size: number } ? number : PositiveNumber;
export function wrong(): Of<Item> { return -1; }
`},
		"void and undefined": {want: isViolated(), source: `
type Of<Type> = Type extends undefined ? number : PositiveNumber;
export function wrong(): Of<void> { return -1; }
`},
	})
}

// The comparison of the types that are no plain objects.
func TestWrongBranchesByKindOfType(test *testing.T) {
	test.Parallel()
	expectWrongPrograms(test, map[string]reportedProgram{
		"a text and a member of an enum with the same text": {want: isViolated(), source: `
enum Color { Red = "red" }
type Of<Type> = Type extends Color ? number : PositiveNumber;
export function wrong(): Of<"red"> { return -1; }
`},
		"boolean and its two values": {want: isViolated(), source: `
type Of<Type> = [Type] extends [true | false] ? PositiveNumber : number;
export function wrong(): Of<boolean> { return -1; }
`},
		"an object and a union of its cases": {want: isViolated(), source: `
type Of<Type> = Type extends { kind: "a" } | { kind: "b" } ? PositiveNumber : number;
export function wrong(): Of<{ kind: "a" | "b" }> { return -1; }
`},
		"an accessor of a class": {want: isViolated(), source: `
class Item { get size(): number { return 1; } }
type Of<Type> = Type extends { size: number } ? PositiveNumber : number;
export function wrong(): Of<Item> { return -1; }
`},
		"a class with a private name": {want: isViolated(), source: `
class Item { #size: number = 1; sizeOf(): number { return this.#size; } }
type Of<Type> = Type extends Item ? number : PositiveNumber;
export function wrong(): Of<{ sizeOf(): number }> { return -1; }
`},
	})
}

// Correct programs whose types were once worked out unlike the checker does.
func TestCorrectProgramsWithComputedTypes(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a recursive union as a type argument": `
type Json = string | number | Json[];
export function right(): Record<"a", Json> { return { a: "x" }; }
`,
		"two recursive unions that are compared": `
type First = string | First[];
type Second = string | number | Second[];
type Of = First extends Second ? 1 : 2;
export function right(value: Of): Of { return value; }
`,
		"a type named like a helper": `
interface _readonlyThing { size: PositiveNumber }
export function right(thing: _readonlyThing): number { return thing.size; }
`,
		"a union with one more field": `
type Either = { kind: "a"; first: number } | { kind: "b"; second: string };
type Merged = Either & { size: PositiveNumber };
export function right(value: Merged): number { return value.kind === "a" ? 1 : 2; }
export function part(value: Partial<Merged>): number { return value.kind === "a" ? 1 : 2; }
export function picked(value: Pick<Merged, "size">): PositiveNumber { return value.size; }
`,
		"one case of a union": `
type Either = { kind: "a"; size: PositiveNumber } | { kind: "b"; second: string };
export function right(value: Either & { kind: "a" }): number { return value.kind === "a" ? 1 : 2; }
`,
		"a union inside of a union": `
type Two = "a" | "b";
type Three = Two | "c";
type Sized = { size: PositiveNumber } | null;
export function right(value: Exclude<Three, "a">): number { return value.length; }
export function some(value: Exclude<Sized | undefined, null>): number { return value === undefined ? 1 : 2; }
export function every(value: NonNullable<Sized | undefined>): PositiveNumber { return value.size; }
`,
	})
}

// The enums, the arrays of a union and the classes among them.
func TestCorrectProgramsWithMoreComputedTypes(test *testing.T) {
	test.Parallel()
	expectCorrectPrograms(test, map[string]string{
		"a constraint that names its own parameter": `
export function right<Type extends Record<string, Type>>(value: Type): number {
  return value === undefined ? 1 : 2;
}
`,
		"two types that extend each other's fields": `
interface First { third?: Third; size: PositiveNumber }
interface Third { both?: Both; price: PositiveNumber }
interface Both extends First, Third { sum: PositiveNumber }
export function right(first: First): PositiveNumber { return first.size; }
export function other(both: Both): PositiveNumber { return both.price; }
`,
		"an enum with a computed member": `
function size(): number { return 3; }
enum Level { Low = 1, High = size() }
enum Flags { First = 1 << 0, Other = "abc".length }
export function right(level: Level): Level { return level; }
export function flags(value: Flags): Flags { return value; }
enum Mixed { Name = "x", Low = -3, Size = "abc".length }
export function name(): Mixed { return Mixed.Name; }
export function mixed(value: Mixed): number { return value === Mixed.Name ? 1 : 2; }
`,
		"two keys renamed to the same one": `
interface Item { size: number; price: PositiveNumber }
type Of<Type> = { [Key in keyof Type as "value"]: Type[Key] };
export function right(): Of<Item> { return { value: -1 }; }
`,
		"an array that two types of a union have": `
interface First { kind: "a"; list: PositiveNumber[] }
interface Second { kind: "b"; list: PositiveNumber[] }
export function right(either: First | Second): void { either.list = [1]; }
`,
		"a class with a private name that is taken apart": `
class Item {
  #size: number = 1;
  readonly price: PositiveNumber = 2;
  sizeOf(): number { return this.#size; }
}
export function right({ price }: Item): PositiveNumber { return price; }
`,
	})
}
