package analyze_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// newestLibrary are the programs that need a member of the standard library
// the virtual project of the tests does not have. The fixture checks them.
func newestLibrary() []string {
	return []string{"copied-reversed", "copied-sorted", "copied-spliced", "copied-with-element", "using-declaration"}
}

// TestEachChangeOfAnArgumentIsFoundOnItsOwn verifies that every program of the
// fixture argument-changes gets a diagnostic besides the one of its control
// function when it is the whole project. In the fixture all of them are one
// project, where a function of one program can be behind a member of another
// one and hide that its own change is not found.
func TestEachChangeOfAnArgumentIsFoundOnItsOwn(test *testing.T) {
	test.Parallel()

	directory := os.DirFS(filepath.Join(
		testenvironment.RepositoryRoot(), "tests", "fixtures", "argument-changes", "src"))

	programs, globError := fs.Glob(directory, "*.ts")
	if globError != nil || len(programs) == settings.EmptyLength {
		test.Fatalf("no programs: %v", globError)
	}

	for _, program := range programs {
		name := strings.TrimSuffix(program, ".ts")
		if slices.Contains(newestLibrary(), name) {
			continue
		}

		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectUseReported(test, directory, program)
		})
	}
}

// expectUseReported analyses one program: its function control returns a
// wrong value, and another diagnostic has to name what the program is about.
func expectUseReported(test *testing.T, directory fs.FS, program string) {
	test.Helper()

	source, readError := fs.ReadFile(directory, program)
	if readError != nil {
		test.Fatal(readError)
	}

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	reported := analyzeModule(test, string(source), solver).Diagnostics

	others := slices.DeleteFunc(slices.Clone(reported), func(current driver.Diagnostic) bool {
		return strings.Contains(current.Message, "return value of control")
	})
	if len(others) == settings.EmptyLength || len(others) == len(reported) {
		test.Errorf("%d of %d diagnostics are not of control, want some, but not all", len(others), len(reported))
	}
}

// overridingModules are two classes that keep an argument, each in a file of
// its own, and a call that can reach both.
func overridingModules() []moduleFile {
	const imports = "import { Base, type Item } from \"./base\";\n"

	return []moduleFile{
		{name: "base.ts", text: libraryImport + `export type Item = { price: PositiveOrZeroNumber };
export class Base { take(item: Item): void { } }
export function use(base: Base): number {
  const item: Item = { price: 1 }; base.take(item); return item.price;
}
`},
		{name: "one.ts", text: imports + `const held: Item[] = [];
export class One extends Base { override take(item: Item): void { held.push(item); } }
`},
		{name: "two.ts", text: imports + `const held: Item[] = [];
export class Two extends Base { override take(item: Item): void { held.push(item); } }
`},
	}
}

// TestNamedPlaceDoesNotDependOnTheOrderOfFiles verifies that an argument two
// overrides keep is reported with the same place for every order of the
// files: the first by path and position.
func TestNamedPlaceDoesNotDependOnTheOrderOfFiles(test *testing.T) {
	test.Parallel()

	for offset := range overridingModules() {
		ordered := overridingModules()
		ordered = append(ordered[offset:], ordered[:offset]...)

		reversed := slices.Clone(ordered)
		slices.Reverse(reversed)

		for _, modules := range [][]moduleFile{ordered, reversed} {
			expectMessages(test, projectMessages(test, modules),
				"[CP401] item is used after it was moved into parameter item of base.take at src/base.ts:5, "+
					"which stores it at src/one.ts:3")
		}
	}
}

// TestNamedPlaceDoesNotDependOnTheOrderOfClasses verifies the same for two
// overrides of one file: the place is the first one in the file.
func TestNamedPlaceDoesNotDependOnTheOrderOfClasses(test *testing.T) {
	test.Parallel()

	const (
		first  = "class One extends Base { override take(item: Item): void { heldOne.push(item); } }\n"
		second = "class Two extends Base { override take(item: Item): void { heldTwo.push(item); } }\n"
	)

	for _, classes := range []string{first + second, second + first} {
		expectMessages(test, analyzeSource(test, ownershipTypes+`
const heldOne: Item[] = []; const heldTwo: Item[] = [];
class Base { take(item: Item): void { } }
`+classes+`export function use(base: Base): number {
  const item: Item = { price: 1 }; base.take(item); return item.price;
}
`), "[CP401] item is used after it was moved into parameter item of base.take at src/main.ts:13, "+
			"which stores it at src/main.ts:10")
	}
}
