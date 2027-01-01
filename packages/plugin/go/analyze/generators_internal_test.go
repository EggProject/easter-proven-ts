package analyze

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// loadedFunction is a function of a loaded module, and an analyzer that has not run.
type loadedFunction struct {
	analyzer *Analyzer
	node     *shimast.Node
}

// functionOf loads a module and returns its function with a name.
func functionOf(test *testing.T, source, name string) loadedFunction {
	test.Helper()

	// The temporary directory of macOS is a symbolic link; TypeScript names the
	// files by their real paths.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}

	analyzer := New(loadModule(test, directory, source), directory, configuration.Defaults(), nil)

	function := analyzer.functionNamed(name)
	if function == nil {
		test.Fatalf("the module has no function %s", name)
	}

	return loadedFunction{analyzer: analyzer, node: function}
}

// loadModule writes a program of one module into a directory and loads it.
func loadModule(test *testing.T, directory, source string) *driver.Program {
	test.Helper()

	configurationPath := filepath.Join(directory, "tsconfig.json")

	for path, content := range map[string]string{
		configurationPath: `{"compilerOptions": {"target": "ESNext", "strict": true, "types": []}, ` +
			`"files": ["main.ts"]}`,
		filepath.Join(directory, "main.ts"): source,
	} {
		writeError := os.WriteFile(path, []byte(content), settings.PrivateFileMode)
		if writeError != nil {
			test.Fatal(writeError)
		}
	}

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

	for _, typeScriptDiagnostic := range program.Diagnostics() {
		test.Fatalf("TypeScript error in the test source: %s", typeScriptDiagnostic.Message)
	}

	return program
}

func (analyzer *Analyzer) functionNamed(name string) *shimast.Node {
	for _, file := range analyzer.program.SourceFiles() {
		if !analyzer.isProjectFile(file) {
			continue
		}

		index := slices.IndexFunc(file.Statements.Nodes, func(statement *shimast.Node) bool {
			return statement.Kind == shimast.KindFunctionDeclaration && statement.Name().Text() == name &&
				statement.Body() != nil
		})
		if index >= settings.FirstElement {
			return file.Statements.Nodes[index]
		}
	}

	return nil
}

func firstLoopOf(function *shimast.Node) *shimast.Node {
	var loop *shimast.Node

	holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		if isLoop(node) {
			loop = node
		}

		return loop != nil
	})

	return loop
}

// generatorProgram is a module, and whether every step of its generator ends.
type generatorProgram struct {
	source  string
	decided bool
}

func generatorPrograms() map[string]generatorProgram {
	const (
		generator = "function* generator(): Generator<number> "
		readsAll  = "export const all = (list: number[]): number[] => [...generator(list)];"
		overList  = "function* generator(list: number[]): Generator<number> { for (const item of list) "
		yieldsBig = "{ if (item > 3) { yield item; } } }"
	)

	return map[string]generatorProgram{
		"a yield in every round": {
			source:  generator + "{ let next = 0; for (;;) { yield next; next = next + 1; } }",
			decided: true,
		},
		"a round without a yield": {
			source:  generator + "{ let next = 0; for (;;) { if (next > 3) { yield next; } next = next + 1; } }",
			decided: false,
		},
		"a round that swallows an error before its yield": {
			source: "declare function check(): void; " + generator +
				"{ for (;;) { try { check(); yield 1; } catch {} } }",
			decided: false,
		},
		"an endless loop in a finally": {
			source:  generator + "{ let left = true; try { yield 1; left = false; } finally { while (left) {} } }",
			decided: false,
		},
		"a yield of an iterable that may be empty": {
			source:  generator + "{ for (;;) { yield* []; } }",
			decided: false,
		},
		"a list that every reader only reads": {source: overList + yieldsBig + " " + readsAll, decided: true},
		"a list that its own code enlarges": {
			source:  overList + "{ list.push(1); if (item > 3) { yield item; } } } " + readsAll,
			decided: false,
		},
		"a list that a reader enlarges": {
			source: overList + yieldsBig + " export function read(): void " +
				"{ const own: number[] = [4]; for (const item of generator(own)) { own.push(item); } }",
			decided: false,
		},
		"a loop of an ordinary function": {
			source: "export function generator(): void { for (;;) {} }", decided: false,
		},
	}
}

// exportedPrograms are modules whose generator another program can read as well.
func exportedPrograms() map[string]generatorProgram {
	const (
		name     = "generator"
		exported = "export function* generator(list: number[]): Generator<number> " +
			"{ for (const item of list) { if (item > 3) { yield item; } } } "
		reads = "export function read(): void { const own: number[] = [4]; for (const item of "
		adds  = "(own)) { own.push(item); } }"
	)

	return map[string]generatorProgram{
		"a list that only a reader outside of the project can enlarge": {source: exported, decided: true},
		"a list that a reader enlarges beside one outside of the project": {
			source: exported + reads + name + adds, decided: false,
		},
		"a generator whose reader has another name for it": {
			source: exported + "const other = " + name + "; " + reads + "other" + adds, decided: false,
		},
		"a list of its own that only a reader outside of the project gets": {
			source: "export function* generator(): Generator<number[]> " +
				"{ const own: number[] = [1]; for (const item of own) { if (item > 3) { yield own; } } }",
			decided: true,
		},
	}
}

// TestGeneratorLoopEnds asks for the first loop of the function generator in each
// program whether every step of the generator through it ends.
func TestGeneratorLoopEnds(test *testing.T) {
	test.Parallel()

	programs := generatorPrograms()
	maps.Copy(programs, exportedPrograms())

	for name, current := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			function := functionOf(test, current.source, "generator")
			prover := function.analyzer.newProver(sourceFileOf(function.node), "generator", function.node)

			if ends := prover.generatorLoopEnds(firstLoopOf(function.node)); ends != current.decided {
				test.Errorf("generatorLoopEnds() = %t, want %t", ends, current.decided)
			}
		})
	}
}
