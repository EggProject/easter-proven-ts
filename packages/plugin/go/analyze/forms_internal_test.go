package analyze

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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
		shimast.KindClassStaticBlockDeclaration, shimast.KindComputedPropertyName, shimast.KindConstructor,
		shimast.KindDecorator, shimast.KindDefaultClause, shimast.KindEndOfFile, shimast.KindEnumDeclaration,
		shimast.KindEnumMember, shimast.KindExportAssignment, shimast.KindExpressionWithTypeArguments,
		shimast.KindGetAccessor, shimast.KindHeritageClause, shimast.KindIndexSignature, shimast.KindJsxAttribute,
		shimast.KindJsxAttributes, shimast.KindJsxClosingElement, shimast.KindJsxClosingFragment,
		shimast.KindJsxExpression, shimast.KindJsxNamespacedName, shimast.KindJsxOpeningElement,
		shimast.KindJsxOpeningFragment, shimast.KindJsxSpreadAttribute, shimast.KindJsxText,
		shimast.KindJsxTextAllWhiteSpaces, shimast.KindMetaProperty, shimast.KindMethodDeclaration,
		shimast.KindModuleBlock, shimast.KindModuleDeclaration, shimast.KindNonNullExpression,
		shimast.KindObjectBindingPattern, shimast.KindOmittedExpression, shimast.KindParameter,
		shimast.KindParenthesizedExpression, shimast.KindPrivateIdentifier, shimast.KindPropertyAssignment,
		shimast.KindPropertyDeclaration, shimast.KindSatisfiesExpression, shimast.KindSemicolonClassElement,
		shimast.KindSetAccessor, shimast.KindSourceFile, shimast.KindSpreadAssignment, shimast.KindTemplateSpan,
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

	for kind := range new(Analyzer).knownForms() {
		if slices.Contains(linkForms(), kind) {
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

	directory := test.TempDir()
	writeSource(test, filepath.Join(directory, "main.ts"),
		"const item: number = 1;\nexport const other: number[] = [item];\n")
	writeSource(test, filepath.Join(directory, "tsconfig.json"),
		`{"compilerOptions":{"strict":true},"files":["main.ts"]}`)

	var options driver.LoadProgramOptions

	program, _, loadError := driver.LoadProgram(directory, "tsconfig.json", options)
	if loadError != nil {
		test.Fatal(loadError)
	}

	test.Cleanup(func() {
		closeError := program.Close()
		if closeError != nil {
			test.Error(closeError)
		}
	})

	analyzer := New(program, directory, configuration.Defaults(), nil)
	file := program.SourceFile(filepath.Join(directory, "main.ts"))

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

func writeSource(test *testing.T, path, text string) {
	test.Helper()

	const ownerOnly = 0o600

	writeError := os.WriteFile(path, []byte(text), ownerOnly)
	if writeError != nil {
		test.Fatal(writeError)
	}
}
