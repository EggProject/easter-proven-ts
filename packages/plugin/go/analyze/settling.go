package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// What a place waits for, as its warning names it.
const (
	awaitedPromise     = "the awaited Promise"
	promiseOfRound     = "each Promise this loop waits for"
	promiseOfDispose   = "the Promise of the disposal at the end of its scope"
	promiseOfGenerator = "the Promise that an async generator awaits here"
)

// enclosingCode is the code around a node: the name of its function, and
// whether that is an async generator, which awaits what it yields and returns.
type enclosingCode struct {
	function         string
	isAsyncGenerator bool
}

// warnAwaits warns at every place of a file where the program goes on only
// when a Promise settles (CP201): an await, a for await, an await using, and a
// yield, a yield* and a return of an async generator. A Promise that never
// settles leaves the code behind it waiting for ever, and nothing proves yet
// that one settles.
func (analyzer *Analyzer) warnAwaits(file *shimast.SourceFile) {
	around := enclosingCode{function: moduleTopLevel, isAsyncGenerator: false}
	analyzer.warnAwaitsIn(file, file.AsNode(), around)
}

// warnAwaitsIn is warnAwaits for the nodes in node.
func (analyzer *Analyzer) warnAwaitsIn(file *shimast.SourceFile, node *shimast.Node, around enclosingCode) {
	analyzer.warnAwaitAt(file, node, around)

	node.ForEachChild(func(child *shimast.Node) bool {
		// Only the body is code of the function: a computed name and a
		// decorator run in the code around it, and an await cannot stand in
		// a parameter.
		if shimast.IsFunctionLike(node) && child == node.Body() {
			body := enclosingCode{function: functionName(node), isAsyncGenerator: isAsyncGenerator(node)}
			analyzer.warnAwaitsIn(file, child, body)
		} else {
			analyzer.warnAwaitsIn(file, child, around)
		}

		return false
	})
}

// warnAwaitAt is warnAwaits for node alone, without the nodes in it.
func (analyzer *Analyzer) warnAwaitAt(file *shimast.SourceFile, node *shimast.Node, around enclosingCode) {
	place, promise := "await", awaitedPromise

	var awaited string

	switch {
	case node.Kind == shimast.KindAwaitExpression && !analyzer.callsRunForever(node.Expression()):
		awaited = nodeText(file, node.Expression())
	case isForAwait(node):
		loop := node.AsForInOrOfStatement()
		node = loop.AwaitModifier
		promise, awaited = promiseOfRound, nodeText(file, loop.Expression)
	case isAwaitUsing(node):
		promise, awaited = promiseOfDispose, declaredNames(file, node)
	case around.isAsyncGenerator && analyzer.awaitsItself(node):
		place, promise = placeInGenerator(node), promiseOfGenerator
		awaited = nodeText(file, node.Expression())
	default:
		return
	}

	report := diagnostic.UnsettledReport{
		Location: analyzer.location(file, node),
		Function: around.function,
		Place:    place,
		Promise:  promise,
		Awaited:  awaited,
	}
	analyzer.report(file, node, diagnostic.UnsettledPromise, report.Format())
}

// isAsyncGenerator reports whether a function is an async generator. It awaits
// the value of a yield and of a return itself (ECMAScript, Yield: "If genKind is
// async, return ? AsyncGeneratorYield(? Await(arg))"), which an async function
// does not do with what it returns, and a generator not with what it yields.
func isAsyncGenerator(function *shimast.Node) bool {
	return function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags &&
		function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// awaitsItself reports whether node of an async generator waits for a Promise
// without the word await: a yield*, and a yield and a return of a value that can
// be a Promise.
func (analyzer *Analyzer) awaitsItself(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindYieldExpression:
		return node.AsYieldExpression().AsteriskToken != nil || analyzer.canBePromise(node.Expression())
	case shimast.KindReturnStatement:
		return analyzer.canBePromise(node.Expression())
	default:
		return false
	}
}

// placeInGenerator is how the warning names a node that awaits itself.
func placeInGenerator(node *shimast.Node) string {
	switch {
	case node.Kind == shimast.KindReturnStatement:
		return "return"
	case node.AsYieldExpression().AsteriskToken != nil:
		return "yield*"
	default:
		return "yield"
	}
}

// canBePromise reports whether the operand of a yield or a return can be a
// Promise; it is nil for one without an operand. What an await gives and an array
// written there are none, and an object written there is one only with a method
// then, which can also come from another object that is spread into it.
func (analyzer *Analyzer) canBePromise(operand *shimast.Node) bool {
	if operand == nil {
		return false
	}

	// An assertion can call a Promise a text, so the value inside it counts.
	given := skipOuter(operand)
	switch given.Kind {
	case shimast.KindAwaitExpression, shimast.KindArrayLiteralExpression:
		return false
	case shimast.KindObjectLiteralExpression:
		return analyzer.mayBeThenable(given) ||
			slices.ContainsFunc(given.Properties(), func(property *shimast.Node) bool {
				return property.Kind == shimast.KindSpreadAssignment
			})
	default:
		return canBeObject(analyzer.checker.GetTypeAtLocation(given))
	}
}

// canBeObject reports whether a value of a type can be an object, and so a
// Promise that its type leaves out. A value of the type void can be one too: a
// function that gives a Promise can stand where one that gives nothing is asked
// for.
func canBeObject(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return slices.ContainsFunc(current.Types(), canBeObject)
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		return !slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return !canBeObject(member)
		})
	default:
		return current.Flags()&(primitiveFlags&^shimchecker.TypeFlagsVoid) == noFlags
	}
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
