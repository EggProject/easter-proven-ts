package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// startsNewTurn reports whether an async function that calls itself at a place
// repeats like a timer: nobody waits for the Promise of the call, and before it
// the function awaited a timer, so everything else got its turn. A place that
// only waited for microtasks keeps everything else out, so its call is an edge.
//
// The await has to stand in the same function, in a statement before the call
// that is always executed before it, and the Promise has to be made there: a
// stored Promise that a timer has settled once lets nobody else in.
func (flow *programFlow) startsNewTurn(call *shimast.Node) bool {
	function := nearestFunction(call)
	if function == nil || !isAsync(function) || isGenerator(function) || !isDiscarded(call) {
		return false
	}

	for child := call; child != function; child = child.Parent {
		parent := child.Parent
		if parent.Kind != shimast.KindBlock {
			continue
		}

		statements := parent.Statements()
		if slices.ContainsFunc(statements[:slices.Index(statements, child)], flow.waitsForTimer) {
			return true
		}
	}

	return false
}

// isDiscarded reports whether a call is a whole statement, also with void.
func isDiscarded(call *shimast.Node) bool {
	whole := withOuter(call)
	if whole.Parent.Kind == shimast.KindVoidExpression {
		whole = withOuter(whole.Parent)
	}

	return whole.Parent.Kind == shimast.KindExpressionStatement
}

// waitsForTimer reports whether a statement is await of a Promise that only a
// timer settles.
func (flow *programFlow) waitsForTimer(statement *shimast.Node) bool {
	if statement.Kind != shimast.KindExpressionStatement {
		return false
	}

	awaited := skipOuter(statement.Expression())

	return awaited.Kind == shimast.KindAwaitExpression &&
		flow.isMadeForTimer(skipOuter(awaited.Expression()), map[*shimast.Node]bool{})
}

// isMadeForTimer reports whether an expression makes a new Promise that only a
// timer settles: new Promise(executor), or a call of a function of the project
// that returns one.
func (flow *programFlow) isMadeForTimer(made *shimast.Node, seen map[*shimast.Node]bool) bool {
	switch made.Kind {
	case shimast.KindNewExpression:
		return flow.callsLibrary(made, promiseFunction) && len(made.Arguments()) == singleMember &&
			flow.settlesInTimer(skipOuter(made.Arguments()[settings.FirstElement]))
	case shimast.KindCallExpression:
		function := flow.constantFunction(skipOuter(made.Expression()))
		if function == nil || seen[function] || isGenerator(function) {
			return false
		}

		seen[function] = true

		return flow.returnsTimer(function, seen)
	default:
		return false
	}
}

// returnsTimer reports whether every call of a function gives a new Promise that
// only a timer settles.
func (flow *programFlow) returnsTimer(function *shimast.Node, seen map[*shimast.Node]bool) bool {
	body := function.Body()
	if body.Kind != shimast.KindBlock {
		return flow.isMadeForTimer(skipOuter(body), seen)
	}

	if isAsync(function) {
		return slices.ContainsFunc(body.Statements(), flow.waitsForTimer)
	}

	statements := body.Statements()
	if len(statements) == settings.EmptyLength {
		return false
	}

	last := statements[len(statements)-singleMember]

	return last.Kind == shimast.KindReturnStatement && last.Expression() != nil &&
		flow.isMadeForTimer(skipOuter(last.Expression()), seen) &&
		!slices.ContainsFunc(statements[:len(statements)-singleMember], containsReturn)
}

// containsReturn reports whether a statement can leave the function around it
// with return.
func containsReturn(node *shimast.Node) bool {
	if node.Kind == shimast.KindReturnStatement {
		return true
	}

	if isCode(node) {
		return false
	}

	return node.ForEachChild(containsReturn)
}

// constantFunction is the function that a name always stands for: a declared
// function, or a constant whose value is a function.
func (flow *programFlow) constantFunction(name *shimast.Node) *shimast.Node {
	if name.Kind != shimast.KindIdentifier {
		return nil
	}

	checker := flow.graph.analyzer.checker

	symbol := checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return nil
	}

	declaration := checker.SkipAlias(symbol).ValueDeclaration()
	if declaration == nil || flow.isForeign(declaration) {
		return nil
	}

	return declaredFunction(declaration)
}

// declaredFunction is the function that a declaration always stands for, or nil.
func declaredFunction(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration) {
		return functionIn(declaration.Initializer())
	}

	if declaration.Kind == shimast.KindFunctionDeclaration && isCode(declaration) {
		return declaration
	}

	return nil
}

// functionIn is the function that an initializer writes, or nil.
func functionIn(initializer *shimast.Node) *shimast.Node {
	if initializer == nil || !isCode(skipOuter(initializer)) {
		return nil
	}

	return skipOuter(initializer)
}

// settlesInTimer reports whether an executor hands the functions that settle the
// Promise to timers only: directly, or inside of the function that a timer calls.
func (flow *programFlow) settlesInTimer(executor *shimast.Node) bool {
	if !isCode(executor) || isAsync(executor) || len(executor.Parameters()) == settings.EmptyLength {
		return false
	}

	names := map[string]bool{}

	for _, parameter := range executor.Parameters() {
		if parameter.Name().Kind != shimast.KindIdentifier || parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return false
		}

		names[parameter.Name().Text()] = true
	}

	return flow.usesInTimer(executor.Body(), names)
}

// usesInTimer reports whether every use of some names stands in the arguments of
// a timer.
func (flow *programFlow) usesInTimer(node *shimast.Node, names map[string]bool) bool {
	if node.Kind == shimast.KindIdentifier {
		return !names[node.Text()] && node.Text() != argumentsName
	}

	return !node.ForEachChild(func(child *shimast.Node) bool {
		return !flow.isCallbackOfTimer(child, names) && !flow.usesInTimer(child, names)
	})
}

// isCallbackOfTimer reports whether a node is what a timer calls: one of some
// names, or a function that is written there. Any other expression could settle
// the Promise while it is evaluated.
func (flow *programFlow) isCallbackOfTimer(node *shimast.Node, names map[string]bool) bool {
	call := node.Parent
	if call.Kind != shimast.KindCallExpression || len(call.Arguments()) == settings.EmptyLength ||
		call.Arguments()[settings.FirstElement] != node || !flow.defers(call) {
		return false
	}

	return isCode(node) || node.Kind == shimast.KindIdentifier && names[node.Text()]
}

// defers reports whether a call hands its callback to a timer.
func (flow *programFlow) defers(call *shimast.Node) bool {
	signature := flow.graph.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || !isPlatformFile(sourceFileOf(signature.Declaration())) {
		return false
	}

	behaviour, listed := flow.ending[libraryName(signature.Declaration())]

	return listed && behaviour.callbacks == defersCallbacks && len(call.Arguments()) > settings.EmptyLength
}

// callsLibrary reports whether a call resolves to a function of the library with
// a name.
func (flow *programFlow) callsLibrary(call *shimast.Node, name string) bool {
	signature := flow.graph.analyzer.checker.GetResolvedSignature(call)

	return signature != nil && signature.Declaration() != nil &&
		isPlatformFile(sourceFileOf(signature.Declaration())) &&
		libraryName(signature.Declaration()) == name
}
