package analyze

import (
	"os"
	"path/filepath"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// functionOf loads a module and returns its function with a name, and an analyzer
// that has not run.
func functionOf(test *testing.T, source, name string) (*Analyzer, *shimast.Node) {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	configurationPath := filepath.Join(directory, "tsconfig.json")

	for path, content := range map[string]string{
		configurationPath:                   `{"compilerOptions": {"target": "ESNext", "strict": true, "types": []}, "files": ["main.ts"]}`,
		filepath.Join(directory, "main.ts"): source,
	} {
		if writeError := os.WriteFile(path, []byte(content), settings.PrivateFileMode); writeError != nil {
			test.Fatal(writeError)
		}
	}

	var options driver.LoadProgramOptions

	program, _, loadError := driver.LoadProgram(directory, configurationPath, options)
	if loadError != nil {
		test.Fatal(loadError)
	}

	test.Cleanup(func() {
		if closeError := program.Close(); closeError != nil {
			test.Error(closeError)
		}
	})

	for _, typeScriptDiagnostic := range program.Diagnostics() {
		test.Fatalf("TypeScript error in the test source: %s", typeScriptDiagnostic.Message)
	}

	analyzer := New(program, directory, configuration.Defaults(), nil)

	for _, file := range program.SourceFiles() {
		if !analyzer.isProjectFile(file) {
			continue
		}

		for _, statement := range file.Statements.Nodes {
			if statement.Kind == shimast.KindFunctionDeclaration && statement.Name().Text() == name &&
				statement.Body() != nil {
				return analyzer, statement
			}
		}
	}

	test.Fatalf("the module has no function %s", name)

	return nil, nil
}

// TestGeneratorLoopEnds asks for the first loop of the function generator in each
// program whether every step of the generator through it ends.
func TestGeneratorLoopEnds(test *testing.T) {
	test.Parallel()

	const readsAll = "export const all = (list: number[]): number[] => [...generator(list)];"

	for name, current := range map[string]struct {
		source  string
		decided bool
	}{
		"a yield in every round": {
			source:  "function* generator(): Generator<number> { let next = 0; for (;;) { yield next; next = next + 1; } }",
			decided: true,
		},
		"a round without a yield": {
			source: "function* generator(): Generator<number> { let next = 0; for (;;) { if (next > 3) { yield next; } " +
				"next = next + 1; } }",
			decided: false,
		},
		"a round that swallows an error before its yield": {
			source: "declare function check(): void; function* generator(): Generator<number> { for (;;) { try { check(); " +
				"yield 1; } catch {} } }",
			decided: false,
		},
		"an endless loop in a finally": {
			source: "function* generator(): Generator<number> { let left = true; try { yield 1; left = false; } finally { " +
				"while (left) {} } }",
			decided: false,
		},
		"a yield of an iterable that may be empty": {
			source:  "function* generator(): Generator<number> { for (;;) { yield* []; } }",
			decided: false,
		},
		"a list that every reader only reads": {
			source: "function* generator(list: number[]): Generator<number> { for (const item of list) { if (item > 3) { " +
				"yield item; } } } " + readsAll,
			decided: true,
		},
		"a list that its own code enlarges": {
			source: "function* generator(list: number[]): Generator<number> { for (const item of list) { list.push(1); " +
				"if (item > 3) { yield item; } } } " + readsAll,
			decided: false,
		},
		"a list that a reader enlarges": {
			source: "function* generator(list: number[]): Generator<number> { for (const item of list) { if (item > 3) { " +
				"yield item; } } } export function read(): void { const own: number[] = [4]; " +
				"for (const item of generator(own)) { own.push(item); } }",
			decided: false,
		},
		"a list that a reader outside of the project can enlarge": {
			source: "export function* generator(list: number[]): Generator<number> { for (const item of list) { " +
				"if (item > 3) { yield item; } } }",
			decided: false,
		},
		"a list of its own that is given away": {
			source: "export function* generator(): Generator<number[]> { const own: number[] = [1]; for (const item of own) { " +
				"if (item > 3) { yield own; } } }",
			decided: false,
		},
		"a loop of an ordinary function": {
			source:  "export function generator(): void { for (;;) {} }",
			decided: false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			analyzer, function := functionOf(test, current.source, "generator")
			prover := analyzer.newProver(sourceFileOf(function), "generator", function)

			var loop *shimast.Node

			holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
				if isLoop(node) {
					loop = node
				}

				return loop != nil
			})

			decided, ends, reason := prover.generatorLoopEnds(loop)
			if decided != current.decided || ends != current.decided || reason != "" {
				test.Errorf(
					"generatorLoopEnds() = %t, %t, %q, want decided and ends %t",
					decided,
					ends,
					reason,
					current.decided,
				)
			}
		})
	}
}
