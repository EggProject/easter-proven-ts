package analyze

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// formsWithoutAnExpression are the forms that hold no expression that runs: names, ends of
// a statement, types, imports and exports of names, and what only declares.
func formsWithoutAnExpression() []shimast.Kind {
	return slices.Concat(linkForms(), []shimast.Kind{
		shimast.KindBreakStatement, shimast.KindContinueStatement, shimast.KindDebuggerStatement,
		shimast.KindEmptyStatement, shimast.KindEndOfFile, shimast.KindIdentifier, shimast.KindIndexSignature,
		shimast.KindInterfaceDeclaration, shimast.KindJsxClosingElement, shimast.KindJsxClosingFragment,
		shimast.KindJsxNamespacedName, shimast.KindJsxOpeningFragment, shimast.KindJsxText,
		shimast.KindJsxTextAllWhiteSpaces, shimast.KindMetaProperty, shimast.KindOmittedExpression,
		shimast.KindPrivateIdentifier, shimast.KindSemicolonClassElement, shimast.KindTypeAliasDeclaration,
	})
}

// writeInEveryForm is the write that the programs of writes-in-every-form.txt have.
const writeInEveryForm = "item.price = -1"

// formsThatHoldTheWrite are the forms that the programs of writes-in-every-form.txt are there
// for, with whether the write stands inside of that form.
func formsThatHoldTheWrite(test *testing.T) map[string]bool {
	test.Helper()

	programs := writesInEveryForm(test)
	texts := map[string]string{singleFile: ""}

	for module, program := range programs {
		texts[module] = program.source
		texts[singleFile] += "import \"./" + strings.TrimSuffix(module, filepath.Ext(module)) + "\";"
	}

	analyzer, forms := loadedFiles(test, texts), map[string]bool{}

	for module, program := range programs {
		title := program.title
		form, _, _ := strings.Cut("Kind"+title, ",")
		file := analyzer.program.SourceFile(filepath.Join(analyzer.workingDirectory, module))

		forms[form] = file != nil && holdsWriteInForm(file, file.AsNode(), form)
		if !forms[form] {
			test.Errorf("the program %q has no write inside of its form", title)
		}
	}

	return forms
}

// titledProgram is a program of writes-in-every-form.txt.
type titledProgram struct{ title, source string }

// writesInEveryForm are the programs of writes-in-every-form.txt by the names of their files.
func writesInEveryForm(test *testing.T) map[string]titledProgram {
	test.Helper()

	const lineEnd = "\n"

	written, readError := os.ReadFile(filepath.Join("testdata", "writes-in-every-form.txt"))
	if readError != nil {
		test.Fatal(readError)
	}

	programs := map[string]titledProgram{}

	for rest := lineEnd + string(written); rest != ""; {
		var program string

		program, rest, _ = strings.Cut(rest, lineEnd+"=== ")

		title, text, found := strings.Cut(program, lineEnd)
		if !found || title == "" {
			continue
		}

		_, source, _ := strings.Cut(text, lineEnd)
		module, extension := "form"+strconv.Itoa(len(programs)), ".ts"

		if strings.HasPrefix(title, "Jsx") {
			extension = ".tsx"
		}

		programs[module+extension] = titledProgram{title: title, source: source}
	}

	return programs
}

// holdsWriteInForm reports whether the write stands inside of a node of a form.
func holdsWriteInForm(file *shimast.SourceFile, node *shimast.Node, name string) bool {
	if node.Kind.String() == name && holdsWrite(file, node) {
		return true
	}

	return node.ForEachChild(func(child *shimast.Node) bool { return holdsWriteInForm(file, child, name) })
}

func holdsWrite(file *shimast.SourceFile, node *shimast.Node) bool {
	if node.Kind == shimast.KindBinaryExpression && nodeText(file, node) == writeInEveryForm {
		return true
	}

	return node.ForEachChild(func(child *shimast.Node) bool { return holdsWrite(file, child) })
}

// TestEveryFormHoldsAWrite walks the list of the compiler: for every form that can hold an
// expression there is a program with a write in it, or somebody decided that it holds none.
// TestAWriteInEveryFormIsProven runs these programs.
func TestEveryFormHoldsAWrite(test *testing.T) {
	test.Parallel()

	written := formsThatHoldTheWrite(test)
	without := formsWithoutAnExpression()

	for kind := range maps.Keys(new(Analyzer).knownForms()) {
		if written[kind.String()] == slices.Contains(without, kind) {
			test.Errorf("%s has a program with a write: %t", kind, written[kind.String()])
		}
	}
}
