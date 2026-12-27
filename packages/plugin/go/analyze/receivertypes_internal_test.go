package analyze

import (
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimcore "github.com/microsoft/typescript-go/shim/core"
	shimparser "github.com/microsoft/typescript-go/shim/parser"
)

// The first declaration that breaks a condition names the place in the message, so the same
// project has to ask them in the same order in every run.
func TestTypesOfAReceiverHaveOneOrder(test *testing.T) {
	test.Parallel()

	const declarations = 32

	source := strings.Repeat("interface Weak { price: number }\n", declarations)
	options := shimast.ExternalModuleIndicatorOptions{JSX: false, Force: false}
	parsed := shimparser.ParseSourceFile(
		shimast.SourceFileParseOptions{
			FileName: "/main.ts", PathKey: "", ExternalModuleIndicatorOptions: options,
		}, source, shimcore.ScriptKindTS)

	owners := newChangeOwners()

	types := owners.of(nil)
	for _, declaration := range slices.Backward(parsed.Statements.Nodes) {
		types = types.joined(owners.of(declaration))
	}

	want := append([]*shimast.Node{nil}, parsed.Statements.Nodes...)
	if !slices.Equal(types.inOrder(), want) {
		test.Error("want the unknown declaration first and the others as they are written")
	}
}
