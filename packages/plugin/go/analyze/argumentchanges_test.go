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

// correctProgram starts the name of a program whose only wrong function is
// control.
const correctProgram = "correct-"

// TestEachProgramIsJudgedOnItsOwn verifies that every program of the fixtures
// whose programs are one file each gets a diagnostic besides the one of its
// control function when it is the whole project, and a correct one does not. In
// a fixture all of them are one project, where a function of one program can be
// behind a member of another one and hide that its own change is not found.
func TestEachProgramIsJudgedOnItsOwn(test *testing.T) {
	test.Parallel()

	for _, fixture := range []string{
		"argument-changes", "shared-results", "ownership-left-early", "ownership-library-callbacks",
		"ownership-stored-parts", "library-runs-project-code", "ownership-holders-wrong",
		"ownership-hidden-calls-wrong", "ownership-method-taken", "ownership-proxy-traps",
		"library-runs-by-name", "library-runs-nothing-harmful", "library-members-replaced-harmlessly",
		"library-runs-hidden-function",
	} {
		expectEachJudged(test, os.DirFS(filepath.Join(
			testenvironment.RepositoryRoot(), "tests", "fixtures", fixture, "src")))
	}
}

func expectEachJudged(test *testing.T, directory fs.FS) {
	test.Helper()

	programs, globError := fs.Glob(directory, "*.ts")
	if globError != nil || len(programs) == settings.EmptyLength {
		test.Fatalf("no programs: %v", globError)
	}

	for _, program := range programs {
		name := strings.TrimSuffix(program, ".ts")
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectJudged(test, directory, program)
		})
	}
}

// getsAnyElement is a correct program with a getter of the type any for an element that is a
// number. What it gives is not known, so the call that defines it is CP200.
const getsAnyElement = "correct-text-of-element-getter.ts"

// expectJudged analyses one program: its function control returns a wrong
// value, and unless the program is correct, another diagnostic has to name what
// it is about. One about the end alone names it neither way: expect.json has these.
func expectJudged(test *testing.T, directory fs.FS, program string) {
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
	if len(others) == len(reported) {
		test.Error("the function control is not reported")
	}

	others = slices.DeleteFunc(others, func(current driver.Diagnostic) bool {
		return isAboutTheEnd(current.Message) || strings.HasPrefix(current.Message, awaitWarning) ||
			program == getsAnyElement && strings.Contains(current.Message, openWrite+"made[0]")
	})

	if correct := strings.HasPrefix(program, correctProgram); correct != (len(others) == settings.EmptyLength) {
		test.Errorf("%d diagnostics are not of control, the program is correct: %t", len(others), correct)
	}
}

// accessorsThatChange has getters that change something and reach each other
// and themselves, also through functions that read every field of an object.
const accessorsThatChange = `
let count = 0;
export interface Plain { depth: number }
export function first(value: Plain, depth: number): number {
  const { ...rest } = value;
  return depth <= 0 ? rest.depth : second(value, depth - 1);
}
export function second(value: Plain, depth: number): number {
  const copy = { ...value };
  return depth <= 0 ? copy.depth : first(value, depth - 1);
}
export function use(): number { return first({ depth: 1 }, 3); }
export class Alpha { get alpha(): number { count += 1; return 1; } }
export class Beta { get beta(): number { count += 1; return count > 5 ? 1 : new Beta().beta; } }
export class Gamma {
  get gamma(): number { count += 1; return count > 5 ? 1 : first({ depth: 1 }, 2) + new Gamma().gamma; }
}
export class Delta { get delta(): number { count += 1; return count > 5 ? 1 : new Epsilon().epsilon; } }
export class Epsilon { get epsilon(): number { count += 1; return count > 5 ? 1 : new Delta().delta; } }
`

// TestAccessorsThatReachEachOtherAreAnalysed verifies that what such accessors
// do is found, whichever of them is reached first: the order was the one of a
// Go map, and some orders ended the plugin.
func TestAccessorsThatReachEachOtherAreAnalysed(test *testing.T) {
	test.Parallel()

	const runs = 10

	solver := &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}

	for range runs {
		diagnostics := analyzeModule(test, accessorsThatChange, solver).Diagnostics
		messages := make([]string, settings.EmptyLength, len(diagnostics))

		for _, reported := range diagnostics {
			messages = append(messages, reported.Message)
		}

		expectMessages(
			test, messages,
			"[CP200] End not proven for the recursion first -> second -> first",
			"[CP200] End not proven for the recursion Beta.beta -> Beta.beta",
			"[CP200] End not proven for the recursion Gamma.gamma -> Gamma.gamma",
			"[CP200] End not proven for the recursion Delta.delta -> Epsilon.epsilon -> Delta.delta",
		)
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
