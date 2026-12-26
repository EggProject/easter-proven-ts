package analyze

import (
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// What an await waits for, as its warning names it.
const (
	awaitedPromise   = "the awaited Promise"
	promiseOfRound   = "each Promise this loop waits for"
	promiseOfDispose = "the Promise of the disposal at the end of its scope"
)

// warnAwaits warns at every place of a file where the program goes on only
// when a Promise settles (CP201): an await, a for await and an await using. A
// Promise that never settles leaves the code behind it waiting for ever, and
// nothing proves yet that one settles.
func (analyzer *Analyzer) warnAwaits(file *shimast.SourceFile) {
	analyzer.warnAwaitsIn(file, file.AsNode(), moduleTopLevel)
}

// warnAwaitsIn is warnAwaits for the nodes in node, which are code of the
// function with the given name.
func (analyzer *Analyzer) warnAwaitsIn(file *shimast.SourceFile, node *shimast.Node, function string) {
	switch {
	case node.Kind == shimast.KindAwaitExpression && !analyzer.callsRunForever(node.Expression()):
		analyzer.warnAwait(file, node, function, awaitedPromise, nodeText(file, node.Expression()))
	case isForAwait(node):
		loop := node.AsForInOrOfStatement()
		analyzer.warnAwait(file, loop.AwaitModifier, function, promiseOfRound, nodeText(file, loop.Expression))
	case isAwaitUsing(node):
		analyzer.warnAwait(file, node, function, promiseOfDispose, declaredNames(file, node))
	default:
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		// Only the body is code of the function: a computed name and a
		// decorator run in the code around it, and an await cannot stand in
		// a parameter.
		if shimast.IsFunctionLike(node) && child == node.Body() {
			analyzer.warnAwaitsIn(file, child, functionName(node))
		} else {
			analyzer.warnAwaitsIn(file, child, function)
		}

		return false
	})
}

// warnAwait reports one CP201 warning at node.
func (analyzer *Analyzer) warnAwait(file *shimast.SourceFile, node *shimast.Node, function, promise, awaited string) {
	report := diagnostic.UnsettledReport{
		Location: analyzer.location(file, node),
		Function: function,
		Promise:  promise,
		Awaited:  awaited,
	}
	analyzer.report(file, node, diagnostic.UnsettledPromise, report.Format())
}

// isAwaitUsing reports whether node is the list of variables of an await using
// declaration, which stands in a statement or in the head of a loop.
func isAwaitUsing(node *shimast.Node) bool {
	return node.Kind == shimast.KindVariableDeclarationList &&
		node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
}

// declaredNames are the names a list of variables declares: "file, lock".
func declaredNames(file *shimast.SourceFile, list *shimast.Node) string {
	declarations := list.AsVariableDeclarationList().Declarations.Nodes

	names := make([]string, settings.EmptyLength, len(declarations))
	for _, declaration := range declarations {
		names = append(names, nodeText(file, declaration.Name()))
	}

	return strings.Join(names, ", ")
}

// callsRunForever reports whether an expression calls the function runForever of
// the library, which goes on for ever on purpose.
func (analyzer *Analyzer) callsRunForever(expression *shimast.Node) bool {
	call := skipOuter(expression)

	return call.Kind == shimast.KindCallExpression && analyzer.isRunForever(call.Expression())
}
