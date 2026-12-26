package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// makesGenerator reports whether a call of a function only makes an iterator,
// whose steps run its body.
func makesGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// calledGenerator is the generator of the project that a call makes, or nil when
// another function could run.
func (analyzer *Analyzer) calledGenerator(call *shimast.Node) *shimast.Node {
	function := analyzer.calledFunction(call, skipOuter(call.Expression()))
	if function == nil || !makesGenerator(function) {
		return nil
	}

	return function
}

// ownIterator is the method [Symbol.iterator] of a new object of a class of the
// project, or nil. Only new names the class for certain: another value of its
// type can have another method.
func (analyzer *Analyzer) ownIterator(expression *shimast.Node) *shimast.Node {
	if expression.Kind != shimast.KindNewExpression {
		return nil
	}

	member := analyzer.checker.GetPropertyOfType(
		analyzer.checker.GetTypeAtLocation(expression),
		shimchecker.Checker_getPropertyNameForKnownSymbolName(analyzer.checker, "iterator"),
	)
	if member == nil || len(member.Declarations()) != singleDeclaration {
		return nil
	}

	method := member.Declarations()[settings.FirstElement]
	if method.Kind != shimast.KindMethodDeclaration || method.Body() == nil ||
		!analyzer.isProjectFile(sourceFileOf(method)) {
		return nil
	}

	return method
}

// endOfIterator is why the iterator that a method returns may not end: the
// generator itself, or each value that the method returns.
func (search *traversalSearch) endOfIterator(method *shimast.Node) string {
	if makesGenerator(method) {
		return search.endOfGenerator(method, nil)
	}

	reason, returns := "", false

	holdsOutsideFunctions(method.Body(), func(node *shimast.Node) bool {
		if node.Kind == shimast.KindReturnStatement {
			returns = true

			if node.Expression() == nil {
				reason = unknownIterator
			} else {
				reason = search.endOf(node.Expression())
			}
		}

		return reason != ""
	})

	if !returns {
		return unknownIterator
	}

	return reason
}

// endOfGenerator is why a generator that is read to its end may not end, or ""
// when it does: every loop of it comes to its end, and every iterable that it
// passes on. The code that reads it runs at each yield, and its parameters stand
// for the arguments of the call.
func (search *traversalSearch) endOfGenerator(function *shimast.Node, arguments []*shimast.Node) string {
	name := functionName(function)

	if search.generators[function] {
		return "the generator " + name + " starts itself again, so its elements may never come to an end"
	}

	inner := *search
	inner.generators = map[*shimast.Node]bool{function: true}

	for known := range search.generators {
		inner.generators[known] = true
	}

	inner.lent = search.withArguments(function, arguments)
	inner.others = search.others || function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags &&
		runsOthers([]*shimast.Node{function.Body()})

	reason := ""

	holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		reason = inner.endOfPart(node)

		return reason != ""
	})

	if reason == "" {
		return ""
	}

	return "the generator " + name + " may never end: " + reason
}

// withArguments adds the parameters of a function that stand for the arguments
// of a call.
func (search *traversalSearch) withArguments(
	function *shimast.Node,
	arguments []*shimast.Node,
) map[*shimast.Symbol]*shimast.Node {
	lent := map[*shimast.Symbol]*shimast.Node{}
	for parameter, argument := range search.lent {
		lent[parameter] = argument
	}

	for position, parameter := range function.Parameters() {
		if position < len(arguments) && parameter.Symbol() != nil &&
			parameter.Name().Kind == shimast.KindIdentifier &&
			parameter.AsParameterDeclaration().DotDotDotToken == nil &&
			!search.analyzer.isAssignedAnywhere(parameter.Symbol()) {
			lent[parameter.Symbol()] = arguments[position]
		}
	}

	return lent
}

// endOfPart is why a part of a generator may not end: a loop or a yield*.
func (search *traversalSearch) endOfPart(node *shimast.Node) string {
	switch {
	case node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken != nil:
		return search.endOf(node.Expression())
	case !isLoop(node) || leavesFirstRound(node):
		return ""
	case node.Kind == shimast.KindForOfStatement && !isForAwait(node):
		inner := *search
		inner.code = append(slices.Clone(search.code), node.AsForInOrOfStatement().Statement)
		inner.present = nil

		return inner.endOf(node.Expression())
	default:
		return search.analyzer.endOfLoop(node)
	}
}

// endOfLoop is why a loop may not end, or "" when it does.
func (analyzer *Analyzer) endOfLoop(loop *shimast.Node) string {
	return "nothing proves that its loop at " + analyzer.location(sourceFileOf(loop), loop) + " ends"
}

// yieldsInEveryRound reports whether every round of a loop that another one
// follows gives an element to the reader of the generator. Such a loop need not
// end: each step of the generator does, and the reader has to stop.
func (analyzer *Analyzer) yieldsInEveryRound(loop *shimast.Node) bool {
	function := enclosingFunction(loop)

	return function != nil && makesGenerator(function) && newPathSearch(analyzer.givesElement).everyRound(loop)
}

// givesElement reports whether a node is a yield, or a yield* of a written array
// that is not empty. Every other yield* can give nothing.
func (*Analyzer) givesElement(node *shimast.Node) bool {
	if node.Kind != shimast.KindYieldExpression {
		return false
	}

	if node.AsYieldExpression().AsteriskToken == nil {
		return true
	}

	passed := skipOuter(node.Expression())

	return passed.Kind == shimast.KindArrayLiteralExpression &&
		slices.ContainsFunc(passed.AsArrayLiteralExpression().Elements.Nodes, func(element *shimast.Node) bool {
			return element.Kind != shimast.KindSpreadElement
		})
}

// restartOf is the place where a generator starts itself again before it gave an
// element, also through other generators, or nil: one step of it is a recursion.
func (analyzer *Analyzer) restartOf(function *shimast.Node) *shimast.Node {
	return analyzer.startOf(function, function, map[*shimast.Node]bool{})
}

func (analyzer *Analyzer) startOf(function, wanted *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	if visited[function] {
		return nil
	}

	visited[function] = true

	var found *shimast.Node

	search := newPathSearch(func(node *shimast.Node) bool {
		return node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken == nil
	})
	search.reached = func(node *shimast.Node) {
		for _, iterable := range startedIterables(node) {
			started := skipOuter(iterable)
			if started.Kind != shimast.KindCallExpression {
				continue
			}

			generator := analyzer.calledGenerator(started)
			if found == nil && generator != nil &&
				(generator == wanted || analyzer.startOf(generator, wanted, visited) != nil) {
				found = node
			}
		}
	}
	search.in(function.Body())

	return found
}

// startedIterables are the iterables whose first step runs at a node.
func startedIterables(node *shimast.Node) []*shimast.Node {
	switch node.Kind {
	case shimast.KindForOfStatement, shimast.KindSpreadElement:
		return []*shimast.Node{node.Expression()}
	case shimast.KindYieldExpression:
		if node.AsYieldExpression().AsteriskToken != nil {
			return []*shimast.Node{node.Expression()}
		}

		return nil
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return node.Arguments()
	case shimast.KindVariableDeclaration:
		if node.Name().Kind == shimast.KindArrayBindingPattern && node.Initializer() != nil {
			return []*shimast.Node{node.Initializer()}
		}

		return nil
	default:
		return nil
	}
}
