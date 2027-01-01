package analyze_test

import "testing"

// TestTypesThatAValueShows verifies that the conditions of a type that no annotation at the
// place shows are found: behind typeof, in the type arguments of a function that is named
// before it is called, and in what a callback takes.
func TestTypesThatAValueShows(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-a-value-shows.txt")
}

// TestObjectsUnderAWeakerType verifies that an object that is changed through a name whose type
// asks for less than its own is reported, and that reading it there is not.
func TestObjectsUnderAWeakerType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-under-a-weaker-type.txt")
}

// TestObjectBehindAnImportedConstant verifies that a constant of the type any hides no object
// when another file declares it.
func TestObjectBehindAnImportedConstant(test *testing.T) {
	test.Parallel()
	expectMessages(test, analyzeProject(test, temporaryProject{
		files: map[string]string{
			"src/hidden.ts": `class Late { forEach(callback: (value: number) => void): void {
	setTimeout((): void => { callback(1); }, 0); } }
export const hidden: any = new Late();
`,
			mainFile: `import { hidden } from "./hidden.js";
export function length(): number { const list: number[] = hidden; return list.length; }
`,
		},
		links: nil, options: nil, roots: nil, exclude: nil,
	}), uncheckedInitial("list"), "asserted value hidden in length",
		"return value of length")
}
