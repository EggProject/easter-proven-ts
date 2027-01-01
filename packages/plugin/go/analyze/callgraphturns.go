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
// The await has to stand in the same function, in front of the call on every path
// to it, and the Promise has to be made there: a stored Promise that a timer has
// settled once lets nobody else in.
func (flow *programFlow) startsNewTurn(call *shimast.Node) bool {
	function := nearestFunction(call)
	if function == nil || !isAsync(function) || isGenerator(function) || !isDiscarded(call) {
		return false
	}

	search := flow.timerSearch(function, map[*shimast.Node]bool{})

	for child := call; child != function; child = child.Parent {
		if child.Parent.Kind == shimast.KindBlock && !search.inAll(statementsBefore(child)).falls {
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

// timerSearch follows the paths of a function up to a wait for a timer: an await, or the return
// of an async function, which waits for what it returns. A wait in a try statement can fail
// before the timer was started, and the code goes on behind it.
func (flow *programFlow) timerSearch(function *shimast.Node, answers map[*shimast.Node]bool) *pathSearch {
	return flow.graph.analyzer.newPathSearch(func(node *shimast.Node) bool {
		isWait := node.Kind == shimast.KindReturnStatement ||
			node.Kind == shimast.KindAwaitExpression && isAsync(function)

		return isWait && node.Expression() != nil && !isTried(node, function) &&
			flow.isMadeForTimer(skipOuter(node.Expression()), answers)
	})
}

// isTried reports whether a try statement stands around a node of a function.
func isTried(node, function *shimast.Node) bool {
	for ; node != function; node = node.Parent {
		if node.Kind == shimast.KindTryStatement {
			return true
		}
	}

	return false
}

// isMadeForTimer reports whether an expression makes a new Promise that only a
// timer settles: new Promise(executor), or a call of a function of the project
// that returns one. The answer about a function that is still looked for is no.
func (flow *programFlow) isMadeForTimer(made *shimast.Node, answers map[*shimast.Node]bool) bool {
	switch made.Kind {
	case shimast.KindNewExpression:
		return flow.isTimerPromise(made)
	case shimast.KindConditionalExpression:
		choice := made.AsConditionalExpression()

		return flow.isMadeForTimer(skipOuter(choice.WhenTrue), answers) &&
			flow.isMadeForTimer(skipOuter(choice.WhenFalse), answers)
	case shimast.KindCallExpression:
		function := flow.constantFunction(skipOuter(made.Expression()))
		if function == nil || isGenerator(function) {
			return false
		}

		if _, isBeingFollowed := answers[function]; !isBeingFollowed {
			answers[function] = false
			answers[function] = flow.returnsTimer(function, answers)
		}

		return answers[function]
	default:
		return false
	}
}

// isTimerPromise reports whether a new makes a Promise that only a timer settles.
func (flow *programFlow) isTimerPromise(made *shimast.Node) bool {
	return flow.callsLibrary(made, promiseFunction) && len(made.Arguments()) == singleMember &&
		flow.settlesInTimer(skipOuter(made.Arguments()[settings.FirstElement]))
}

// returnsTimer reports whether every path through a function waits for a new Promise that only a
// timer settles, or returns one.
func (flow *programFlow) returnsTimer(function *shimast.Node, answers map[*shimast.Node]bool) bool {
	search, body := flow.timerSearch(function, answers), function.Body()
	if body.Kind != shimast.KindBlock {
		return search.always(body) || flow.isMadeForTimer(skipOuter(body), answers)
	}

	left := search.in(body)

	return !left.falls && !left.returns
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
		return initializedFunction(declaration.Initializer())
	}

	if declaration.Kind == shimast.KindFunctionDeclaration && isCode(declaration) {
		return declaration
	}

	return nil
}

// initializedFunction is the function that an initializer writes, or nil.
func initializedFunction(initializer *shimast.Node) *shimast.Node {
	if initializer == nil || !isCode(skipOuter(initializer)) {
		return nil
	}

	return skipOuter(initializer)
}

// settlesInTimer reports whether an executor hands the functions that settle the
// Promise to timers only: directly, or inside of the function that a timer calls.
func (flow *programFlow) settlesInTimer(executor *shimast.Node) bool {
	const settlingFunctions = 2

	if !isCode(executor) || isAsync(executor) || len(executor.Parameters()) == settings.EmptyLength ||
		slices.ContainsFunc(executor.Parameters(), isPatternOrRest) {
		return false
	}

	names := map[string]bool{}
	reads := []*shimast.Node{executor.Body()}

	for position, parameter := range executor.Parameters() {
		names[parameter.Name().Text()] = position < settlingFunctions

		if parameter.Initializer() != nil {
			reads = append(reads, parameter.Initializer())
		}
	}

	return all(reads, func(code *shimast.Node) bool { return flow.usesInTimer(code, names) })
}

// isPatternOrRest reports whether a parameter has no name for one argument.
func isPatternOrRest(parameter *shimast.Node) bool {
	return parameter.Name().Kind != shimast.KindIdentifier || parameter.AsParameterDeclaration().DotDotDotToken != nil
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
