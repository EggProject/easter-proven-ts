package analyze

import (
	"iter"
	"path/filepath"
	"slices"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestTheOrderOfPlacesHasNoTies verifies that variables that stand at one place in
// two files, and calls that start at one place, have one order: they come out of a
// Go map, so with a tie a message would depend on the run.
func TestTheOrderOfPlacesHasNoTies(test *testing.T) {
	test.Parallel()

	analyzer := loadedFiles(test, map[string]string{
		"main.ts":  "import \"./first\";\nimport \"./second\";\nmake()();\n",
		"first.ts": "export let price = 1;\n", "second.ts": "export let price = 1;\n",
	})
	first, second := variableOf(analyzer, "first.ts"), variableOf(analyzer, "second.ts")

	for _, given := range [][]*shimast.Symbol{{first, second}, {second, first}} {
		ordered := inDeclarationOrder(bindingsOf(given))
		if !slices.Equal(ordered, []*shimast.Symbol{first, second}) {
			test.Error("want the variable of first.ts before that of second.ts")
		}
	}

	statements := onlyFile(analyzer).Statements.Nodes
	last := statements[len(statements)-singleArgument].Expression()

	if !comesBefore(last.Expression(), last) || comesBefore(last, last.Expression()) {
		test.Error("want make() before make()()")
	}
}

// variableOf is the variable that a file declares with its first statement.
func variableOf(analyzer *Analyzer, name string) *shimast.Symbol {
	file := analyzer.program.SourceFile(filepath.Join(analyzer.workingDirectory, name))
	declarations := file.Statements.Nodes[settings.FirstElement].AsVariableStatement().DeclarationList

	return declarations.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Symbol()
}

// bindingsOf gives the symbols in the order in which they stand.
func bindingsOf(symbols []*shimast.Symbol) iter.Seq2[*shimast.Symbol, bool] {
	return func(yield func(*shimast.Symbol, bool) bool) {
		for _, symbol := range symbols {
			if !yield(symbol, true) {
				return
			}
		}
	}
}
