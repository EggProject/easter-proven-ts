package analyze

import (
	"strconv"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// localFunctions are local functions that are only called, and others that are
// used in another way, named in a function beside one with the same name.
const localFunctions = `
interface Holder { inner: () => void }
export function called(): void { function inner(): void {} inner(); if (Math.random() > 0.5) { inner(); } }
export function passed(run: (task: () => void) => void): void { function inner(): void {} run(inner); }
export function returned(): () => void { function inner(): void {} inner(); return inner; }
export function shorthand(): Holder { function inner(): void {} return { inner }; }
export function assigned(): void { const inner = (): void => {}; const other = inner; other(); }
export function typed(): void { function inner(): void {} type Inner = typeof inner; const own: Inner[] = []; inner(); }
export function calledInParentheses(): void { function inner(): void {} (inner)(); }
export function given(list: number[]): void { function inner(): void {} list.forEach(inner); }
export function firstValue(list: number[]): void {
  function inner(): void {}
  list.reduce((all: () => void, _one: number): (() => void) => all, inner);
}
export function calledAgain(): void { const inner = (): void => {}; inner(); }
`

// TestALocalFunctionEscapesWhenItIsNotOnlyCalled verifies the answer that is
// read from the table of the names of a file, also beside functions of the same
// name that are used in another way.
func TestALocalFunctionEscapesWhenItIsNotOnlyCalled(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, localFunctions)
	walker := analyzer.newOwnershipWalker(onlyFile(analyzer), nil)

	want := map[string]bool{
		"called": false, "passed": true, "returned": true, "shorthand": true, "assigned": true, "calledAgain": false,
		"typed": false, "calledInParentheses": false, "given": true, "firstValue": true,
	}
	seen := settings.EmptyLength

	for _, statement := range onlyFile(analyzer).Statements.Nodes {
		if statement.Kind != shimast.KindFunctionDeclaration {
			continue
		}

		seen++

		if symbol := walker.symbolOf(innerName(statement)); walker.localFunctionEscapes(symbol) !=
			want[statement.Name().Text()] {
			test.Errorf("the function in %s escapes: %t", statement.Name().Text(), !want[statement.Name().Text()])
		}
	}

	if seen != len(want) {
		test.Errorf("%d functions were asked about, want %d", seen, len(want))
	}
}

// innerName is where the name inner is declared in a function.
func innerName(function *shimast.Node) *shimast.Node {
	var (
		found *shimast.Node
		read  func(node *shimast.Node) bool
	)

	read = func(node *shimast.Node) bool {
		if found == nil && node.Kind == shimast.KindIdentifier && node.Text() == "inner" {
			found = node
		}

		return found != nil || node.ForEachChild(read)
	}
	function.Body().ForEachChild(read)

	return found
}

// TestTheNamesOfAFileAreReadOnce verifies that the question whether a function
// names an object is answered once for each variable: a function that reads one
// object many times was walked once for every read, which the memory of the
// analysis does not show.
func TestTheNamesOfAFileAreReadOnce(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
interface Box { value: number }
export function run(later: (task: () => void) => void, show: (value: number) => void): void {
  const box: Box = { value: 1 };
  later((): void => {
`+strings.Repeat("    show(box.value);\n", settings.ReadsOfOneObject)+`  });
}
`)
	analyzer.Run()

	if files := len(analyzer.nameUses); files != singleArgument {
		test.Errorf("the names of %d files were read, want one file", files)
	}

	uses := settings.EmptyLength

	for asked := range analyzer.objectNames {
		if asked.symbol.Name() == "box" {
			uses++
		}
	}

	if uses != singleArgument {
		test.Errorf("%d answers are kept about the object, want one", uses)
	}
}

// TestHelpersWithOneNameAreNumbered verifies the names of helpers whose types
// have the same name, beside a type that has the name with a number already.
func TestHelpersWithOneNameAreNumbered(test *testing.T) {
	test.Parallel()

	const (
		firstName    = "Item"
		numberedName = "Item2"
		checkName    = "_check"
		secondName   = 2
	)

	analyzer := loaded(test, "export {};\n")
	edits := newFileEdits(analyzer, onlyFile(analyzer))
	given := func(base string) string {
		name := edits.uniqueName(base)
		edits.helpers[name] = new(shape)

		return name
	}

	for index, asked := range []struct{ base, want string }{
		{base: firstName, want: firstName},
		{base: numberedName, want: numberedName},
		{base: firstName, want: "Item3"},
		{base: firstName, want: "Item4"},
		{base: numberedName, want: numberedName + strconv.Itoa(secondName)},
		{base: checkName, want: checkName + strconv.Itoa(secondName)},
	} {
		if name := given(asked.base); name != asked.want {
			test.Errorf("helper %d of %s has the name %s, want %s", index, asked.base, name, asked.want)
		}
	}
}

// TestAssignmentsAreSearchedOnce verifies that the search for the assignments of a variable
// is kept: a recursion that is reported lets every other one of its circle be judged again,
// and each time the whole program was walked for its parameters.
func TestAssignmentsAreSearchedOnce(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
export function first(left: number): void { if (left > 1) { first(left + 1); second(left); } }
export function second(right: number): void { if (right > 2) { second(right + 1); first(right); } }
`)
	analyzer.solver = &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit}
	reported := analyzer.Run().Diagnostics

	const reports, parameters = 3, 2

	if len(reported) != reports {
		test.Errorf("%d recursions are reported, want %d", len(reported), reports)
	}

	if answers := len(analyzer.assigned); answers != parameters {
		test.Errorf("%d answers are kept, want one for each of the %d parameters", answers, parameters)
	}
}
