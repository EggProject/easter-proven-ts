package analyze

import (
	"io/fs"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// unlistedFunctions names the functions of the library of TypeScript that are in no list.
	unlistedFunctions = "functions-in-no-list.txt"
	reasonPrefix      = "reason: "
	// noOwner stands in this file for the owner of a function that is no member.
	noOwner = "-"
	// languageLibrary begins the name of each file of the library of TypeScript.
	languageLibrary = "lib."
	// readCells are what one conversion reads: the argument itself, and what is in it.
	readCells = 2
)

// TestEveryFunctionOfTheLibraryIsListed compares the lists of the functions that end with the
// declarations: a listed name that nothing declares is never found, and a function that is in
// neither list has no reason why its calls stay undecided.
func TestEveryFunctionOfTheLibraryIsListed(test *testing.T) {
	test.Parallel()

	declared, listed, unlisted := declaredFunctions(test), followedFunctions(), unlistedNames(test, unlistedFunctions)

	expectDeclared(test, declared, maps.Keys(listed))
	expectDeclared(test, declared, maps.Keys(unlisted))

	for _, name := range slices.Sorted(maps.Keys(declared)) {
		_, isListed := listed[listedName(name)]

		if isListed == unlisted[name] && (isListed || declared[name]) {
			test.Errorf("%s stands in both lists or in none: %t", name, isListed)
		}
	}
}

// expectDeclared reports the names of a list that no declaration has.
func expectDeclared(test *testing.T, declared map[string]bool, names iter.Seq[string]) {
	test.Helper()

	for _, name := range slices.Sorted(names) {
		if _, isDeclared := declared[name]; !isDeclared {
			test.Errorf("%s is in a list, and no declaration has this name", name)
		}
	}
}

// TestAFunctionThatWritesIsNotReadAsOneThatOnlyReads keeps the functions that change an object
// out of the list that the rules for loops and for sizes read: with Object.defineProperty in it
// a getter that makes a list longer passed (Object.defineProperty(list, 0, { get })).
func TestAFunctionThatWritesIsNotReadAsOneThatOnlyReads(test *testing.T) {
	test.Parallel()

	ending := endingFunctions()

	for _, group := range writingFunctions() {
		for name := range group.members() {
			if _, isListed := ending[name]; isListed {
				test.Errorf("%s changes an object, and endingFunctions names it", name)
			}
		}
	}
}

// declaredFunctions are the names of the functions of the platform. The value says that the
// library of TypeScript declares it, not the declarations of Node.js: Node.js has no
// specification, and its functions stay undecided unless its documentation shows their end.
func declaredFunctions(test *testing.T) map[string]bool {
	test.Helper()

	declared := map[string]bool{}

	for _, file := range libraryFiles(test) {
		addFunctions(file.AsNode(), strings.HasPrefix(baseName(file), languageLibrary), declared)
	}

	// A member whose name is no text has none.
	delete(declared, "")

	return declared
}

// baseName is the name of a file without its folder.
func baseName(file *shimast.SourceFile) string { return filepath.Base(string(file.FileName())) }

// libraryFiles are the files of the platform in a program that uses the page and Node.js.
func libraryFiles(test *testing.T) []*shimast.SourceFile {
	test.Helper()

	directory := realTemporaryDirectory(test)
	configurationPath := filepath.Join(directory, "tsconfig.json")
	typeRoots := filepath.ToSlash(filepath.Join(testenvironment.RepositoryRoot(), "node_modules", "@types"))
	writeProjectFile(test, configurationPath, `{"compilerOptions":{"strict":true,"target":"ESNext","module":"esnext",`+
		`"moduleResolution":"bundler","lib":["ESNext","DOM","DOM.Iterable","DOM.AsyncIterable"],"types":["node"],`+
		`"typeRoots":["`+typeRoots+`"]},"files":["src/main.ts"]}`)
	writeProjectFile(test, filepath.Join(directory, settlingSource), noLibrary)

	var options driver.LoadProgramOptions

	program, _, loadError := driver.LoadProgram(directory, configurationPath, options)
	if loadError != nil {
		test.Fatal(loadError)
	}

	test.Cleanup(func() {
		closeError := program.Close()
		if closeError != nil {
			test.Error(closeError)
		}
	})

	return slices.DeleteFunc(slices.Clone(program.TSProgram.GetSourceFiles()), func(file *shimast.SourceFile) bool {
		return !isPlatformFile(file)
	})
}

// addFunctions adds the names of the functions that a file declares.
func addFunctions(file *shimast.Node, isLanguage bool, declared map[string]bool) {
	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if namesFunction(node) {
			name := libraryName(node)
			declared[name] = declared[name] || isLanguage
		}

		return node.ForEachChild(visit)
	}

	file.ForEachChild(visit)
}

// namesFunction reports whether a declaration names a function: a type of a function does
// so only behind a member or a variable.
func namesFunction(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindMethodSignature, shimast.KindMethodDeclaration, shimast.KindCallSignature,
		shimast.KindConstructSignature, shimast.KindConstructor, shimast.KindFunctionDeclaration:
		return true
	case shimast.KindFunctionType, shimast.KindConstructorType:
		holder := node.Parent
		for holder.Kind == shimast.KindParenthesizedType || holder.Kind == shimast.KindUnionType {
			holder = holder.Parent
		}

		return holder.Kind == shimast.KindPropertySignature || holder.Kind == shimast.KindPropertyDeclaration ||
			holder.Kind == shimast.KindVariableDeclaration
	default:
		return false
	}
}

// unlistedNames reads the names behind the reasons of a file in testdata.
func unlistedNames(test *testing.T, file string) map[string]bool {
	test.Helper()

	text, readError := fs.ReadFile(os.DirFS("testdata"), file)
	if readError != nil {
		test.Fatal(readError)
	}

	names := map[string]bool{}
	_, groups, _ := strings.Cut(string(text), reasonPrefix)

	for line := range strings.Lines(groups) {
		if strings.HasPrefix(line, reasonPrefix) {
			continue
		}

		owner, members, _ := strings.Cut(line, ": ")
		for _, member := range listedNames(members) {
			names[strings.TrimPrefix(owner+memberSeparator+member, noOwner+memberSeparator)] = true
		}
	}

	return names
}

// TestSignaturesOfOneFunctionConvertOnce counts what String(value) converts. When its two
// signatures, the one of the call and the one of new, each converted everything, the graph of a
// program with many conversions of unknown values took nearly twice the time.
func TestSignaturesOfOneFunctionConvertOnce(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "export function text(value: unknown): string { return String(value); }\n")
	files := analyzer.followedFiles()
	flow := analyzer.newValueFlow(newEmptyGraph(analyzer), files)
	flow.follow(files)

	converted := settings.EmptyLength

	for step := range flow.handled {
		if step.way == toJSONMember {
			converted++
		}
	}

	if converted != readCells {
		test.Errorf("String(value) converts %d cells, not %d", converted, readCells)
	}
}
