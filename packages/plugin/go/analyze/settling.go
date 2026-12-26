package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// runForeverName is the function of the library for work that is endless on
// purpose.
const runForeverName = "runForever"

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
	case node.Kind == shimast.KindAwaitExpression && !analyzer.isRunForever(node.Expression()):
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

// isRunForever reports whether an expression calls the function runForever of
// the library, which goes on for ever on purpose. Every declaration of the
// function has to stand in the library, because a project can write another
// function with the name and can add declarations to a module.
func (analyzer *Analyzer) isRunForever(expression *shimast.Node) bool {
	call := skipOuter(expression)
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	symbol := analyzer.calleeSymbol(skipOuter(call.Expression()))
	if symbol == nil || symbol.Name() != runForeverName || len(symbol.Declarations()) == settings.EmptyLength {
		return false
	}

	return !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return !analyzer.isLibraryFile(sourceFileOf(declaration))
	})
}

// calleeSymbol is what a callee stands for, or nil for a property of
// anything but the import of a whole module: the type of an object can be a
// claim (as typeof library), and its function another one than the type says.
func (analyzer *Analyzer) calleeSymbol(callee *shimast.Node) *shimast.Symbol {
	if callee.Kind == shimast.KindPropertyAccessExpression {
		if !analyzer.isNamespaceImport(callee.Expression()) {
			return nil
		}

		callee = callee.Name()
	}

	return analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(callee))
}

// isNamespaceImport reports whether an expression is the name of an import of
// a whole module (import * as library).
func (analyzer *Analyzer) isNamespaceImport(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression)

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindNamespaceImport
	})
}
