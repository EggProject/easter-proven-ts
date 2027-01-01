package analyze_test

import "testing"

// remember has a parameter like the initial state of a React hook.
const remember = `
declare function remember<State>(initial: State | (() => State)): State;
interface Item { readonly price: PositiveNumber }
`

// A number, string, boolean, object or array is no function, so it has to keep
// the condition of another member of the union.
func TestWrongValuesOfUnionsWithFunctions(test *testing.T) {
	test.Parallel()

	expectWrongPrograms(test, map[string]reportedProgram{
		"a number as an argument of a generic function": {want: isViolated(), source: remember + `
export function wrong(price: number): void { remember<PositiveNumber>(price); }
`},
		"an object as an argument of a generic function": {want: isViolated(), source: remember + `
export function wrong(price: number): void { remember<Item>({ price }); }
`},
		"an array as an argument of a generic function": {want: isViolated(), source: remember + `
export function wrong(price: number): void { remember<readonly Item[]>([{ price }]); }
`},
		"a number as a result": {want: isViolated(), source: `
export function wrong(price: number): PositiveNumber | (() => PositiveNumber) { return price; }
`},
		"a function with a wrong result": {want: isUnfollowedTwice(), source: remember + `
export function wrong(): void { remember<PositiveNumber>((): number => -1); }
`},
		"a variable that holds a function with a wrong result": {want: isUnfollowedTwice(), source: remember + `
export function wrong(): void { const make = (): number => -1; remember<PositiveNumber>(make); }
`},
	})
}

func TestCorrectValuesOfUnionsWithFunctions(test *testing.T) {
	test.Parallel()

	expectCorrectPrograms(test, map[string]string{
		"a number as an argument of a generic function": remember + `
export function correct(price: PositiveNumber): void { remember<PositiveNumber>(price); }
`,
		"an object as an argument of a generic function": remember + `
export function correct(price: PositiveNumber): void { remember<Item>({ price }); }
`,
		"an array as an argument of a generic function": remember + `
export function correct(price: PositiveNumber): void { remember<readonly Item[]>([{ price }]); }
`,
		"a number as a result": `
export function correct(price: PositiveNumber): PositiveNumber | (() => PositiveNumber) { return price; }
`,
	})
}
