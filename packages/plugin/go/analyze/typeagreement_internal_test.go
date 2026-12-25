package analyze

import (
	"os"
	"path/filepath"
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
	directory := test.TempDir()
	source := `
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
type T23 = ` + "`price${string}`" + `;
type T24 = symbol;
type T25 = object;
type T26 = string;
type T27 = bigint;
export {};
`
	files := map[string]string{"main.ts": source, "tsconfig.json": `{"compilerOptions": {"strict": true}, "files": ["main.ts"]}`}
	for name, text := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
	}

	program, parseDiagnostics, loadError := driver.LoadProgram(
		directory, filepath.Join(directory, "tsconfig.json"), driver.LoadProgramOptions{})
	if loadError != nil || len(parseDiagnostics) > settings.EmptyLength {
		test.Fatal(loadError, parseDiagnostics)
	}

	defer func() { _ = program.Close() }()

	analyzer := New(program, directory, configuration.Options{Exclude: nil}, &smt.Solver{Path: "", Rlimit: settings.ResourceLimit})

	var written []*shimast.Node

	for _, statement := range program.SourceFile(filepath.Join(directory, "main.ts")).Statements.Nodes {
		if statement.Kind == shimast.KindTypeAliasDeclaration {
			written = append(written, statement.Type())
		}
	}

	if len(written) == settings.EmptyLength {
		test.Fatal("no types")
	}

	for left, first := range written {
		for right, second := range written {
			compared := comparedType{
				resolved: analyzer.resolveShape(first), declared: analyzer.checker.GetTypeAtLocation(second), optional: false,
			}
			if analyzer.agrees(compared) != (left == right) {
				test.Errorf("T%d and T%d: agrees is %t", left, right, left != right)
			}
		}
	}
}
