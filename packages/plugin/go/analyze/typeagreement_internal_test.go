package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// TestADifferentTypeDoesNotAgree compares the shape of each type with the type
// of every other one: only a type agrees with itself. A wrong shape would leave
// a value unchecked, so this difference has to be seen.
func TestADifferentTypeDoesNotAgree(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	program := programOf(test, directory, `
type T0 = { price: number };
type T1 = { price: number; name: string };
type T2 = { price?: number };
type T3 = { price: string };
type T4 = number[];
type T5 = readonly number[];
type T6 = [number, number];
type T7 = [number, string];
type T8 = number | undefined;
type T9 = "price";
type T10 = "name" | "price";
type T11 = 5;
type T12 = unknown;
type T13 = never;
type T14 = Map<string, number>;
type T15 = Set<number>;
type T16 = 5n;
type T17 = boolean;
type T18 = true;
type T19 = null;
type T20 = { price: number } | undefined;
type T21 = { price: { price: number } };
type T22 = number;
type T23 = `+"`price${string}`"+`;
type T24 = symbol;
type T25 = object;
type T26 = string;
type T27 = bigint;
export {};
`)
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	analyzer := New(program, directory, configuration.Options{Exclude: nil}, solver)

	var written []*shimast.Node

	for _, statement := range singleSource(program, directory).Statements.Nodes {
		if statement.Kind == shimast.KindTypeAliasDeclaration {
			written = append(written, statement.Type())
		}
	}

	if len(written) == settings.EmptyLength {
		test.Fatal("no types")
	}

	for position := range written {
		expectOnlyItselfToAgree(test, analyzer, written, position)
	}
}

func expectOnlyItselfToAgree(test *testing.T, analyzer *Analyzer, written []*shimast.Node, position int) {
	test.Helper()

	resolved := analyzer.resolveShape(written[position])

	for other, typeNode := range written {
		declared := analyzer.checker.GetTypeAtLocation(typeNode)
		agrees := analyzer.agrees(comparedType{resolved: resolved, declared: declared, optional: false})

		if agrees != (position == other) {
			test.Errorf("T%d and T%d: agrees is %t", position, other, position != other)
		}
	}
}

// programOf loads a program of one file, main.ts.
func programOf(test *testing.T, directory, source string) *driver.Program {
	test.Helper()

	files := map[string]string{
		singleFile:                 source,
		settings.ConfigurationFile: `{"compilerOptions": {"strict": true}, "files": ["main.ts"]}`,
	}
	for name, text := range files {
		writeError := os.WriteFile(filepath.Join(directory, name), []byte(text), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}

	var loadOptions driver.LoadProgramOptions

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory, filepath.Join(directory, settings.ConfigurationFile), loadOptions)
	if loadError != nil || len(parseDiagnostics) > settings.EmptyLength {
		test.Fatal(loadError, parseDiagnostics)
	}

	test.Cleanup(func() {
		closeError := program.Close()
		if closeError != nil {
			test.Error(closeError)
		}
	})

	return program
}

func singleSource(program *driver.Program, directory string) *shimast.SourceFile {
	return program.SourceFile(filepath.Join(directory, singleFile))
}

// A type agrees inside of itself only when the whole type does. What was found out
// about its parts on that assumption does not outlive it.
func TestAnAssumedAgreementEndsWithTheAssumption(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	program := programOf(test, directory, `
interface First { second: Second; broken: number }
interface Second { first: First }
type Both = [First, Second];
export {};
`)
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	analyzer := New(program, directory, configuration.Options{Exclude: nil}, solver)

	statements := singleSource(program, directory).Statements.Nodes
	both := statements[slices.IndexFunc(statements, isTypeAlias)].Type()

	members := analyzer.resolveShape(both).members
	first, second := members[keyMember], members[valueMember]
	fieldNamed(first.fields, "broken").shape = literalShape(undefinedText)

	clear(analyzer.agreements)

	types := both.Elements()

	for _, compared := range []comparedType{
		{resolved: first, declared: analyzer.checker.GetTypeAtLocation(types[keyMember]), optional: false},
		{resolved: second, declared: analyzer.checker.GetTypeAtLocation(types[valueMember]), optional: false},
	} {
		if analyzer.agrees(compared) {
			test.Errorf("%s agrees", compared.resolved.name)
		}
	}
}
