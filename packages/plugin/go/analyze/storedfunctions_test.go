package analyze_test

import (
	"strings"
	"testing"
)

// storedFunctions declares functions that ask for more, or promise less, than a place of the types Loose and
// Gives allows.
const storedFunctions = `
type Loose = (price: number) => number;
type Strict = (price: PositiveNumber) => number;
type Gives = () => PositiveNumber;
function strict(price: PositiveNumber): number { return price; }
function loose(price: number): number { return price; }
function weak(): number { return -1; }
function strong(): PositiveNumber { return 1; }
export const used: readonly unknown[] = [strict, loose, weak, strong];
`

// The parts of the reasons that name what does not fit.
const (
	weakerParameter = "the parameter price of"
	weakerResult    = "the result of"
)

func wrongStorings(storings map[string]reportedProgram) map[string]reportedProgram {
	programs := make(map[string]reportedProgram, len(storings))
	for name, one := range storings {
		program := cutLines(one.source, endSign).program
		signs := strings.TrimSuffix(one.source, program)
		programs[name] = reportedProgram{source: signs + storedFunctions + program, want: one.want}
	}

	return programs
}

func correctStorings(storings map[string]string) map[string]string {
	programs := make(map[string]string, len(storings))
	for name, source := range storings {
		programs[name] = storedFunctions + source
	}

	return programs
}

// TestFunctionsInObjectLiteralsKeepTheirType verifies that every form of a property of a literal is
// compared with what the place asks of it.
func TestFunctionsInObjectLiteralsKeepTheirType(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, wrongStorings(map[string]reportedProgram{
		"under a key of a Record": {
			source: `export const all: Record<string, Loose> = { a: strict };`, want: []string{weakerParameter},
		},
		"under an index signature beside a field": {
			source: `export const all: { a: Gives; [key: string]: Gives } = { a: strong, b: weak };`,
			want:   []string{weakerResult},
		},
		"under a name that is not known": {
			source: `export function all(key: string): Record<string, Loose> { return { [key]: strict }; }`,
			want:   []string{weakerParameter},
		},
		"in an object that becomes a Record": {
			source: `const held = { a: strict }; export const all: Record<string, Loose> = held;`,
			want:   []string{weakerParameter},
		},
		"in an object for an optional member": {
			source: `const held = { read: strict }; export const all: { read?: Loose } = held;`,
			want:   []string{weakerParameter},
		},
		"from a get": {
			source: `
export function all(): { readonly read: Loose } { return { get read(): Strict { return strict; } }; }`,
			want: []string{weakerParameter},
		},
		"from an object that is spread under a condition": {
			source: `
export function all(flag: boolean): { read: Loose } { return { read: loose, ...(flag && { read: strict }) }; }`,
			want: []string{weakerParameter},
		},
		"from an object that can be missing": {
			source: `export function all(more?: { read: Strict }): { readonly read?: Loose } { return { ...more }; }`,
			want:   []string{weakerParameter},
		},
		"in the member of a union that the literal is": {
			source: `
type Kinds = { kind: "a"; read: Gives } | { kind: "b"; read: () => number };
export const all: Kinds = { kind: "a", read: weak };`,
			want: []string{weakerResult},
		},
	}))
	expectCorrectPrograms(test, correctStorings(map[string]string{
		"a Record": `
const held = { a: loose };
export const all: Record<string, Loose> = { ...held, b: loose };
export const same: Record<string, Loose> = held;
export function named(key: string): Record<string, Loose> { return { ...held, [key]: loose }; }`,
		"a get": `export function all(): { readonly read: Strict } { return { get read(): Loose { return loose; } }; }`,
		"a spread under a condition": `
export function all(flag: boolean): { readonly read: Loose } { return { read: loose, ...(flag && { read: loose }) }; }`,
		"another member of a union": `
type Kinds = { kind: "a"; read: Gives } | { kind: "b"; read: () => number };
export const all: Kinds = { kind: "b", read: weak };`,
	}))
}

// TestFunctionsInListsKeepTheirType verifies that an element is compared with the type of its position,
// also behind a spread list, and that the elements of a spread argument are compared with the parameters.
func TestFunctionsInListsKeepTheirType(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, wrongStorings(map[string]reportedProgram{
		"behind a spread tuple": {
			source: `
export function all(pair: [Gives, () => number]): [Gives, () => number, Gives] { return [...pair, weak]; }`,
			want: []string{weakerResult},
		},
		"in a spread argument": {
			source: `
function take(first: number, second: Loose): number { return second(first); }
export function all(both: [number, Strict]): number { return take(...both); }`,
			want: []string{weakerParameter},
		},
		"in the list of a rest parameter": {
			source: `
function take(...all: Loose[]): number { return all.length; }
export function all(list: Strict[]): number { return take(...list); }`,
			want: []string{weakerParameter},
		},
	}))
	expectCorrectPrograms(test, correctStorings(map[string]string{
		"a spread tuple": `
export function all(pair: [Strict, Loose]): [Loose, Strict, Loose, Strict] { return [loose, ...pair, strict]; }`,
		"a spread argument": `
function take(first: Strict, second: Loose): number { return first(1) + second(1); }
export function all(both: [Strict, Loose]): number { return take(...both); }`,
		"the list of a rest parameter": `
function take(...all: Strict[]): number { return all.length; }
export function all(list: Loose[]): number { return take(...list); }`,
	}))
}

// TestFunctionsWrittenWithoutAnAnnotationKeepTheirType verifies that the operators and the functions of
// Object that write a value are compared with what the place shows.
func TestFunctionsWrittenWithoutAnAnnotationKeepTheirType(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, wrongStorings(map[string]reportedProgram{
		"with &&=": {
			source: `export function all(): number { let read = loose; read &&= strict; return read(-1); }`,
			want:   []string{weakerParameter},
		},
		"into a variable with an asserted value": {
			source: `
export function all(): number { let read = undefined as Loose | undefined; read = strict; return read(-1); }`,
			want: []string{weakerParameter},
		},
		"as the value of ??=": {
			source: `
export function all(given: { read?: Strict }): Loose { return (given.read ??= loose); }`,
			want: []string{weakerParameter},
		},
		"with a descriptor that has only a set": {
			source: endSign + `Object.defineProperty(held, "read", { set(): void {} })
export function all(held: { read: Loose }): void { Object.defineProperty(held, "read", { set(): void {} }); }`,
			want: []string{"a value whose type is not known to fit", "the type of Object.defineProperty"},
		},
		"with a descriptor without a value, where the class of the object can have a get": {
			source: `
export function all(held: { read: Loose }): void { Object.defineProperty(held, "read", { enumerable: false }); }`,
			want: []string{"a value whose type is not known to fit"},
		},
		"with Object.assign under a condition": {
			source: `
export function all(held: { read: Loose }, flag: boolean): void { Object.assign(held, flag && { read: strict }); }`,
			want: []string{weakerParameter},
		},
	}))
	expectCorrectPrograms(test, correctStorings(map[string]string{
		"Object.assign under a condition": `
export function all(held: { read: Loose }, flag: boolean): void { Object.assign(held, flag && { read: loose }); }`,
		"a descriptor without a value": `
export function all(): void {
  const held: { read: Loose } = { read: loose };
  Object.defineProperty(held, "read", { enumerable: false });
}`,
	}))
}

// TestFunctionsForATypeParameterKeepTheirType verifies that the type of a type parameter comes from the
// annotation of the other argument and from a function that is declared with its name.
func TestFunctionsForATypeParameterKeepTheirType(test *testing.T) {
	test.Parallel()

	const generic = `
function apply<Given, Result>(given: Given, change: (given: Given) => Result): Result { return change(given); }
function memo<Given, Result>(made: (given: Given) => Result): (given: Given) => Result { return made; }
export const both: readonly unknown[] = [apply, memo];
`

	expectWrongPrograms(test, wrongStorings(map[string]reportedProgram{
		"for a plain number": {
			source: generic + `export function all(price: number): number { return apply(price, strict); }`,
			want:   []string{weakerParameter},
		},
	}))
	expectCorrectPrograms(test, correctStorings(map[string]string{
		"for a number with the condition": generic + `
export function all(price: PositiveNumber): number { return apply(price, strict); }`,
		"for the function itself": generic + `export const kept: Strict = memo(strict);`,
	}))
}

// TestClassInAUnionIsCalledWithItsConstructor verifies that new on one of several classes proves the
// arguments against the parameters of the constructors.
func TestClassInAUnionIsCalledWithItsConstructor(test *testing.T) {
	test.Parallel()

	const classes = `
class First { readonly size: number; constructor(price: PositiveNumber) { this.size = price; } }
class Second { readonly size: number; constructor(price: number) { this.size = price; } }
class Without { readonly size: number = 1; }
export const made: readonly unknown[] = [First, Second, Without];
`

	expectWrongPrograms(test, wrongStorings(map[string]reportedProgram{
		"a number without the condition": {
			source: classes + `
export function all(made: typeof First | typeof Second): number { return new made(-1).size; }`,
			want: []string{"argument price of made"},
		},
	}))
	expectCorrectPrograms(test, correctStorings(map[string]string{
		"a number with the condition": classes + `
export function all(made: typeof First | typeof Second): number { return new made(1).size; }`,
		"a class without a constructor": classes + `
export function all(made: typeof Without | typeof Second): number { return new made(-1).size; }`,
	}))
}

// TestFunctionsInATypeOfAPackageKeepTheirType verifies that the members of an object type that a package
// declares are compared.
func TestFunctionsInATypeOfAPackageKeepTheirType(test *testing.T) {
	test.Parallel()

	messagesOf := func(main string) []string {
		project := packageOfPrices(
			`export interface Options { onPrice?: (price: number) => number; name?: string }
export declare function run(given: Options): void;`,
			"export function run(given) {}",
			`import { run, type Options } from "pricing";
function strict(price: PositiveNumber): number { return price; }
function loose(price: number): number { return price; }
export const used: readonly unknown[] = [run, strict, loose];
export type Used = [Options, PositiveOrZeroNumber];
`+main)

		return analyzeProject(test, project)
	}

	expectMessages(test, messagesOf(`export const all: Options = { onPrice: strict };`), weakerParameter)
	expectMessages(test, messagesOf(`export function all(): void { run({ onPrice: strict }); }`), weakerParameter,
		notProvenEnd("run({ onPrice: strict })"))
	expectMessages(test, messagesOf(`
const held = { onPrice: loose };
export const all: Options = { ...held, name: "a" };
export function use(): void { const own = { onPrice: loose }; run(own); run({ onPrice: loose }); }`),
		notProvenEnd("run(own)"), notProvenEnd("run({ onPrice: loose })"))
}

// A package can leave out the type of a parameter, which "skipLibCheck" hides.
func TestFunctionTypeOfAPackageWithoutAParameterTypeIsCompared(test *testing.T) {
	test.Parallel()

	project := packageOfPrices(
		"export type Read = (price) => number;\nexport declare function run(read: Read): void;",
		"export function run(read) {}",
		`import { run } from "pricing";
function loose(price: number): number { return price; }
export type Used = PositiveNumber | PositiveOrZeroNumber;
export function all(): void { run(loose); }
`)
	project.options = map[string]any{skipLibraryOption: true}

	expectMessages(test, analyzeProject(test, project), notProvenEnd("run(loose)"))
}
