package analyze

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"weak"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// unwrittenForms are the forms no source file has after it was parsed without
// an error, or only one that TypeScript refuses in strict mode.
func unwrittenForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindMissingDeclaration, shimast.KindNotEmittedTypeElement, shimast.KindPartiallyEmittedExpression,
		shimast.KindSyntaxList, shimast.KindSyntheticExpression, shimast.KindSyntheticReferenceExpression,
		shimast.KindWithStatement,
	}
}

// TestEveryFormHasARule walks the list of the compiler, so a form that a new
// version of TypeScript adds fails here until somebody decides what it does.
func TestEveryFormHasARule(test *testing.T) {
	test.Parallel()

	analyzer := new(Analyzer)

	for kind := range shimast.KindCount {
		if analyzer.knowsForm(kind) == slices.Contains(unwrittenForms(), kind) {
			test.Errorf("%s is known: %t", kind, analyzer.knowsForm(kind))
		}
	}
}

// passedForms have no rule of their own in the ownership rules: all they do is
// what their parts do.
func passedForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindArrayBindingPattern, shimast.KindAsExpression, shimast.KindBindingElement,
		shimast.KindCaseBlock, shimast.KindCaseClause, shimast.KindCatchClause,
		shimast.KindClassStaticBlockDeclaration, shimast.KindConstructor,
		shimast.KindDecorator, shimast.KindDefaultClause, shimast.KindEndOfFile, shimast.KindEnumDeclaration,
		shimast.KindEnumMember, shimast.KindExportAssignment, shimast.KindExpressionWithTypeArguments,
		shimast.KindGetAccessor, shimast.KindHeritageClause, shimast.KindIndexSignature, shimast.KindJsxAttribute,
		shimast.KindJsxAttributes, shimast.KindJsxClosingElement, shimast.KindJsxClosingFragment,
		shimast.KindJsxExpression, shimast.KindJsxNamespacedName, shimast.KindJsxOpeningElement,
		shimast.KindJsxOpeningFragment, shimast.KindJsxText,
		shimast.KindJsxTextAllWhiteSpaces, shimast.KindMetaProperty, shimast.KindMethodDeclaration,
		shimast.KindModuleBlock, shimast.KindModuleDeclaration, shimast.KindNonNullExpression,
		shimast.KindObjectBindingPattern, shimast.KindOmittedExpression, shimast.KindParameter,
		shimast.KindParenthesizedExpression, shimast.KindPrivateIdentifier, shimast.KindPropertyAssignment,
		shimast.KindPropertyDeclaration, shimast.KindSatisfiesExpression, shimast.KindSemicolonClassElement,
		shimast.KindSetAccessor, shimast.KindSourceFile, shimast.KindTemplateSpan,
		shimast.KindTypeAssertionExpression, shimast.KindTypeOfExpression, shimast.KindVariableDeclaration,
		shimast.KindVariableDeclarationList, shimast.KindVoidExpression,
	}
}

// TestOwnershipRulesDecideEveryForm does the same for the ownership rules: a form
// is walked by a rule, or somebody decided that its parts are enough.
func TestOwnershipRulesDecideEveryForm(test *testing.T) {
	test.Parallel()

	walker := new(ownershipWalker)
	rules := slices.Concat(
		slices.Collect(maps.Keys(walker.expressionWalkers())), slices.Collect(maps.Keys(walker.statementWalkers())),
	)

	implicit := new(Analyzer).implicitForms()

	for kind := range new(Analyzer).knownForms() {
		if _, runs := implicit[kind]; runs || slices.Contains(linkForms(), kind) {
			// What a form runs without a call is a rule of every analyzer.
			continue
		}

		if slices.Contains(rules, kind) == slices.Contains(passedForms(), kind) {
			test.Errorf("%s has a rule of the ownership rules: %t", kind, slices.Contains(rules, kind))
		}
	}
}

// TestPassedNamesAreReported shows what happens when a rule forgets a part: a
// name that the ownership rules did not walk is undecided, and one they did is
// not reported.
func TestPassedNamesAreReported(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "const item: number = 1;\nexport const other: number[] = [item];\n")
	file := onlyFile(analyzer)

	walked := analyzer.newOwnershipWalker(file, nil)
	walked.statements(file.Statements.Nodes)
	walked.checkWalked(file.AsNode())

	if len(analyzer.diagnostics) > settings.EmptyLength {
		test.Errorf("want no diagnostic for names that were walked, got %+v", analyzer.diagnostics)
	}

	analyzer.newOwnershipWalker(file, nil).checkWalked(file.AsNode())

	var messages strings.Builder
	for _, reported := range analyzer.diagnostics {
		messages.WriteString(reported.Message)
	}

	if strings.Count(messages.String(), "obligation:  item\n") != singleArgument {
		test.Errorf("want one diagnostic for the name nobody walked, got %q", messages.String())
	}
}

// singleFile is the file of a program that has one.
const singleFile = "main.ts"

// loaded is an analyzer for a program of one file.
func loaded(test *testing.T, text string) *Analyzer {
	test.Helper()

	return loadedFiles(test, map[string]string{singleFile: text})
}

// loadedFiles is an analyzer for a program of some files; main.ts names the others.
func loadedFiles(test *testing.T, texts map[string]string) *Analyzer {
	test.Helper()

	directory := test.TempDir()
	for name, text := range texts {
		place := filepath.Join(directory, name)

		folderError := os.MkdirAll(filepath.Dir(place), settings.TestDirectoryMode)
		if folderError != nil {
			test.Fatal(folderError)
		}

		writeSource(test, place, text)
	}

	writeSource(test, filepath.Join(directory, settings.ConfigurationFile),
		`{"compilerOptions":{"strict":true,"jsx":"preserve"},"files":["main.ts"]}`)

	var options driver.LoadProgramOptions

	program, parseDiagnostics, loadError := driver.LoadProgram(directory, settings.ConfigurationFile, options)
	if loadError != nil {
		test.Fatal(loadError)
	}

	if len(parseDiagnostics) > settings.EmptyLength {
		test.Fatalf("configuration diagnostics: %+v", parseDiagnostics)
	}

	test.Cleanup(func() {
		closeError := program.Close()
		if closeError != nil {
			test.Error(closeError)
		}

		// A test keeps its cleanups until its parent ends, and with them the program.
		program = nil
	})

	// These tests ask about the program and not for a proof. A question that comes up in a run fails
	// to start this solver, which is reported, and a test that needs the answer gives it z3.
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}

	return New(program, directory, configuration.Defaults(), solver)
}

// onlyFile is the one file of an analyzer that loaded made.
func onlyFile(analyzer *Analyzer) *shimast.SourceFile {
	return analyzer.program.SourceFile(filepath.Join(analyzer.workingDirectory, singleFile))
}

// quietForms run no code but that of their parts, of a function they name, or of
// a function that is called there.
func quietForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindAsExpression, shimast.KindBindingElement, shimast.KindBlock, shimast.KindBreakStatement,
		shimast.KindCallExpression, shimast.KindCaseBlock, shimast.KindCaseClause, shimast.KindCatchClause,
		shimast.KindClassDeclaration, shimast.KindClassExpression, shimast.KindClassStaticBlockDeclaration,
		shimast.KindConditionalExpression, shimast.KindConstructor, shimast.KindContinueStatement,
		shimast.KindDebuggerStatement, shimast.KindDecorator, shimast.KindDefaultClause,
		shimast.KindDeleteExpression, shimast.KindDoStatement, shimast.KindEmptyStatement, shimast.KindEndOfFile,
		shimast.KindEnumDeclaration, shimast.KindEnumMember, shimast.KindExportAssignment,
		shimast.KindExpressionStatement, shimast.KindExpressionWithTypeArguments, shimast.KindForStatement,
		shimast.KindFunctionDeclaration, shimast.KindFunctionExpression, shimast.KindGetAccessor,
		shimast.KindHeritageClause, shimast.KindIfStatement, shimast.KindIndexSignature,
		shimast.KindInterfaceDeclaration, shimast.KindJsxAttribute, shimast.KindJsxAttributes,
		shimast.KindJsxClosingElement, shimast.KindJsxClosingFragment, shimast.KindJsxElement,
		shimast.KindJsxExpression, shimast.KindJsxFragment, shimast.KindJsxNamespacedName,
		shimast.KindJsxOpeningElement, shimast.KindJsxOpeningFragment, shimast.KindJsxSelfClosingElement,
		shimast.KindJsxText, shimast.KindJsxTextAllWhiteSpaces, shimast.KindLabeledStatement,
		shimast.KindMetaProperty, shimast.KindMethodDeclaration, shimast.KindModuleBlock,
		shimast.KindModuleDeclaration, shimast.KindNewExpression, shimast.KindNonNullExpression,
		shimast.KindOmittedExpression, shimast.KindParameter, shimast.KindParenthesizedExpression,
		shimast.KindPrivateIdentifier, shimast.KindPropertyAssignment, shimast.KindPropertyDeclaration,
		shimast.KindSatisfiesExpression, shimast.KindSemicolonClassElement, shimast.KindSetAccessor,
		shimast.KindShorthandPropertyAssignment, shimast.KindSourceFile, shimast.KindSwitchStatement,
		shimast.KindTaggedTemplateExpression, shimast.KindTemplateSpan, shimast.KindThrowStatement,
		shimast.KindTryStatement, shimast.KindTypeAliasDeclaration, shimast.KindTypeAssertionExpression,
		shimast.KindTypeOfExpression, shimast.KindVariableDeclaration, shimast.KindVariableStatement,
		shimast.KindVoidExpression, shimast.KindWhileStatement,
	}
}

// triedElsewhere run hidden code, but no program of the family can have them: a
// global variable is one of the family library-runs-the-project, and JSX needs a
// file of its own (TestSpreadAttributesAreRead).
func triedElsewhere() []shimast.Kind {
	return []shimast.Kind{shimast.KindIdentifier, shimast.KindJsxSpreadAttribute}
}

// formsWithHiddenCode are the statements of the family hidden-code-at-every-form
// of tests/wrong-programs/programs.json, by the form each of them is there for.
func formsWithHiddenCode(test *testing.T) map[string][]string {
	test.Helper()

	text, readError := os.ReadFile(filepath.Join(
		testenvironment.RepositoryRoot(), "tests", "wrong-programs", "programs.json"))
	if readError != nil {
		test.Fatal(readError)
	}

	var programs struct {
		Families map[string]struct {
			Axes map[string]map[string]map[string]string `json:"axes"`
		} `json:"families"`
	}

	parseError := json.Unmarshal(text, &programs)
	if parseError != nil {
		test.Fatal(parseError)
	}

	statements := map[string][]string{}
	for _, form := range programs.Families["hidden-code-at-every-form"].Axes["form"] {
		statements["Kind"+form["kind"]] = append(statements["Kind"+form["kind"]], form["form"])
	}

	return statements
}

// TestHiddenCodeIsTriedForEveryForm walks the list of the compiler: for every
// form there is a wrong program in which it runs code that no call shows, or
// somebody decided that it runs none.
func TestHiddenCodeIsTriedForEveryForm(test *testing.T) {
	test.Parallel()

	analyzer := new(Analyzer)
	tried := formsWithHiddenCode(test)
	untried := slices.Concat(quietForms(), linkForms(), triedElsewhere())

	for kind := range analyzer.knownForms() {
		if _, isTried := tried[kind.String()]; isTried == slices.Contains(untried, kind) {
			test.Errorf("%s has a wrong program with hidden code: %t", kind, isTried)
		}
	}

	for kind := range analyzer.implicitForms() {
		if slices.Contains(quietForms(), kind) {
			test.Errorf("%s runs code, and stands among the forms that run none", kind)
		}
	}
}

// TestProgramsHaveTheirForm verifies that each program of the family has the form
// it is there for.
func TestProgramsHaveTheirForm(test *testing.T) {
	test.Parallel()

	for name, statements := range formsWithHiddenCode(test) {
		file := onlyFile(loaded(test, "async function* run(source: any): AsyncGenerator<any> { {\n"+
			strings.Join(statements, "\n} {\n")+"\n} }"))

		var found int

		file.Statements.Nodes[settings.FirstElement].Body().ForEachChild(func(block *shimast.Node) bool {
			if holdsForm(block, name) {
				found++
			}

			return false
		})

		if found != len(statements) {
			test.Errorf("%s: %d of %d programs have it", name, found, len(statements))
		}
	}
}

// TestCircularMembersEnd verifies that members whose types only show in each
// other, which is an error of TypeScript, do not stop the analysis.
func TestCircularMembersEnd(test *testing.T) {
	test.Parallel()

	programs := map[string]string{
		"fields": "export class Pair { first = this.second; second = this.first; }\n" +
			"export function change(pair: Pair): void { pair.first = 1; }\n",
		"three fields": "export class Pair { first = this.second; second = this.third; third = this.first; }\n" +
			"export function change(pair: Pair, other: Pair): void { pair.first = other.second; }\n",
		"itself": "export class Pair { first = this.first; }\n" +
			"export function change(pair: Pair): void { pair.first = 1; }\n",
		"variables": "export const pair = { first: 1, get second() { return pair.second; } };\n" +
			"export function change(): void { pair.first = pair.second; }\n",
		"variable of a loop over itself": "interface Branch { weight: number; branches: Branch[] }\n" +
			"export function weigh(branch: Branch, later: (() => number)[]): void {\n" +
			"  later.push((): number => { var part: Branch = branch;\n" +
			"    for (var part of part.branches) { part.weight; } return 0; });\n}\n",
	}

	for name, text := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if loaded(test, text).Run() == nil {
				test.Error("want a result")
			}
		})
	}
}

// TestLeftOperandOfAndCanBeAbsent verifies that the element of a list that can
// be shorter is not trusted to be there where && gives it, and that ?? and ||
// give it only when it is there.
func TestLeftOperandOfAndCanBeAbsent(test *testing.T) {
	test.Parallel()

	for operator, absent := range map[string]bool{"&&": true, "??": false, "||": false} {
		test.Run(operator, func(test *testing.T) {
			test.Parallel()

			analyzer := loaded(test,
				"export function first(list: Item[], other: Item): Item { return list[0] "+operator+" other; }\n"+
					"interface Item { price: number }\n")
			function := onlyFile(analyzer).Statements.Nodes[settings.FirstElement]
			result := function.Body().Statements()[settings.FirstElement].Expression()

			if want := (typeTrust{checked: true, absent: absent}); analyzer.trustOf(result) != want {
				test.Errorf("want %v, got %v", want, analyzer.trustOf(result))
			}
		})
	}
}

// TestFunctionInTwoPlacesKeepsBoth verifies that a function that stands in an
// object of the project and in one of the library is not taken for the first only.
func TestFunctionInTwoPlacesKeepsBoth(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "const next = (): IteratorResult<number> => ({ done: true, value: undefined });\n"+
		"export const own = { next, [Symbol.iterator](): Iterator<number> { return { next }; } };\n"+
		"export const steps = [1][Symbol.iterator]();\nsteps.next = next;\n")

	members := analyzer.runMembers(memberKey{name: anyName, kind: nextMember})
	if !slices.ContainsFunc(members, analyzer.memberIndex().reachesLibrary) {
		test.Errorf("no step reaches the library: %v", members)
	}
}

func holdsForm(node *shimast.Node, name string) bool {
	return node.Kind.String() == name ||
		node.ForEachChild(func(child *shimast.Node) bool { return holdsForm(child, name) })
}

func writeSource(test *testing.T, path, text string) {
	test.Helper()

	const ownerOnly = 0o600

	writeError := os.WriteFile(path, []byte(text), ownerOnly)
	if writeError != nil {
		test.Fatal(writeError)
	}
}

// TestAProgramIsReleasedAfterItsTest finds a program that stays in the memory until the last test of
// the package ends. All of them together took more memory than the computers of the CI have.
func TestAProgramIsReleasedAfterItsTest(test *testing.T) {
	test.Parallel()

	var kept weak.Pointer[driver.Program]

	// This runs after the parallel test below has ended, while the outer test still holds it.
	test.Cleanup(func() {
		runtime.GC()

		if kept.Value() != nil {
			test.Error("the program of a test that has ended is still in the memory")
		}
	})

	test.Run("a test that loads a program", func(inner *testing.T) {
		inner.Parallel()

		kept = weak.Make(loadedFiles(inner, map[string]string{singleFile: "export {};"}).program)
	})
}
