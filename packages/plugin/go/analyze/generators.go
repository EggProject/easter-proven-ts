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
		inner := *search
		inner.reader = nil

		return inner.endOf(node.Expression())
	case !isLoop(node) || leavesFirstRound(node):
		return ""
	case node.Kind == shimast.KindForOfStatement && !isForAwait(node):
		inner := *search
		inner.code = append(slices.Clone(search.code), node.AsForInOrOfStatement().Statement)
		inner.present, inner.reader = nil, nil

		return inner.endOf(node.Expression())
	default:
		return search.analyzer.endOfLoop(node)
	}
}

// endOfLoop is why a loop may not end, or "" when it does.
func (analyzer *Analyzer) endOfLoop(loop *shimast.Node) string {
	if analyzer.endingLoops[loop] {
		return ""
	}

	return "nothing proves that its loop at " + analyzer.location(sourceFileOf(loop), loop) + " ends"
}

// yieldsInEveryRound reports whether every round of a loop that another one
// follows gives an element to the reader of the generator. Such a loop need not
// end: each step of the generator does, and the reader has to stop.
func (analyzer *Analyzer) yieldsInEveryRound(loop *shimast.Node) bool {
	function := enclosingFunction(loop)

	return function != nil && makesGenerator(function) && newPathSearch(analyzer.givesElement).everyRound(loop)
}

// generatorLoopEnds answers for a loop that belongs directly to a generator
// whether every step of the generator through it ends. It decides two cases: every
// round that another one follows gives an element, or the loop reads a value to
// which neither its own code nor a reader of the generator can add. Every other
// loop is not decided here and has to end by the rules for all loops. A loop
// without an end is right only for a reader that stops, so this is no answer to
// the question whether the generator can be read to its end: endOfGenerator asks
// that for each reader.
func (prover *prover) generatorLoopEnds(loop *shimast.Node) (decided, ends bool, reason string) {
	analyzer := prover.analyzer

	function := enclosingFunction(loop)
	if !isLoop(loop) || function == nil || !makesGenerator(function) {
		return false, false, ""
	}

	analyzer.endingLoops[loop] = prover.endsByMeasure(loop)

	covered := analyzer.endingLoops[loop] || analyzer.yieldsInEveryRound(loop) ||
		analyzer.endsForEveryReader(loop, function)

	return covered, covered, ""
}

// endsByMeasure reports whether the loop that the prover runs ends by the rules for
// all loops: then the generator can be read to its end as well.
func (prover *prover) endsByMeasure(loop *shimast.Node) bool {
	if len(prover.loops) == settings.EmptyLength || goesOnWhile(loop) == nil {
		return false
	}

	if !prover.movesList(loop) && !prover.hasMeasure(prover.loops[len(prover.loops)-1], loop) {
		return false
	}

	prover.analyzer.noteLimits(loop)

	return true
}

// endsForEveryReader reports whether a for...of statement of a generator comes to
// its end, whoever reads the generator.
func (analyzer *Analyzer) endsForEveryReader(loop, function *shimast.Node) bool {
	if loop.Kind != shimast.KindForOfStatement || isForAwait(loop) ||
		analyzer.endOfTraversal(analyzer.loopTraversal(sourceFileOf(loop), loop)) != "" {
		return false
	}

	viewed, _ := analyzer.viewOf(loop.Expression())
	if analyzer.makesCollection(viewed) ||
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(viewed)) == fixedCollection {
		return true
	}

	root := analyzer.rootOf(viewed)
	if root.symbol != nil && !root.isPath && (root.origin == moduleOrigin && analyzer.neverGrows(root.symbol) ||
		root.origin == newOrigin && analyzer.holdsAlone(root.symbol)) {
		return true
	}

	return analyzer.everyReaderEnds(function, &readerSearch{visited: map[*shimast.Node]bool{}, allowsOthers: false})
}

// readerSearch looks at the readers of a generator, and at those of the generators
// that read it.
type readerSearch struct {
	visited map[*shimast.Node]bool
	// allowsOthers leaves out the readers of an exported generator that stand outside
	// of the project.
	allowsOthers bool
}

// everyReaderEnds reports whether every reader of a generator is known and is
// proven to come to its end, with the code that it runs between two elements. A
// generator that is exported can have a reader outside of the project.
func (analyzer *Analyzer) everyReaderEnds(function *shimast.Node, search *readerSearch) bool {
	if search.visited[function] {
		return true
	}

	search.visited[function] = true

	symbol := function.Symbol()
	if symbol == nil || function.Name() == nil || function.Kind != shimast.KindFunctionDeclaration ||
		!search.allowsOthers && function.ModifierFlags()&shimast.ModifierFlagsExport != noFlags {
		return false
	}

	return analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		if mention.Parent == function || search.allowsOthers &&
			keepsName(mention) {
			return true
		}

		call := withOuter(mention).Parent

		return call != nil && call.Kind == shimast.KindCallExpression && call.Expression() == withOuter(mention) &&
			analyzer.readerEnds(call, search)
	})
}

// readerEnds reports whether the code that reads the generator of a call comes to
// its end. A generator that reads it has readers of its own.
func (analyzer *Analyzer) readerEnds(call *shimast.Node, search *readerSearch) bool {
	place := withOuter(call).Parent
	file := sourceFileOf(call)

	if around := enclosingFunction(call); around != nil && makesGenerator(around) &&
		!analyzer.everyReaderEnds(around, search) {
		return false
	}

	switch place.Kind {
	case shimast.KindYieldExpression:
		return true
	case shimast.KindForOfStatement:
		return leavesFirstRound(place) || analyzer.endOfTraversal(analyzer.loopTraversal(file, place)) == ""
	case shimast.KindVariableDeclaration:
		pattern := place.Name()
		if pattern.Kind != shimast.KindArrayBindingPattern {
			return false
		}

		return analyzer.everyEnds(patternTraversal(file, pattern))
	case shimast.KindSpreadElement, shimast.KindCallExpression, shimast.KindNewExpression:
		found := analyzer.traversalsOf(file, place)

		return slices.ContainsFunc(found, func(read traversal) bool { return skipOuter(read.iterable) == call }) &&
			analyzer.everyEnds(found)
	default:
		return false
	}
}

func (analyzer *Analyzer) everyEnds(traversals []traversal) bool {
	return !slices.ContainsFunc(traversals, func(read traversal) bool { return analyzer.endOfTraversal(read) != "" })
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

// givesBetween reports whether the codes of a part are generators that start each
// other only with yield*, each time behind an element of their own. A generator
// that a step starts gives an element before it starts another one, so a step has
// no endless chain of these calls, and between two steps the reader decides.
// Whether a reader stops is asked where it reads: endOfGenerator refuses every
// generator that starts itself again.
//
// Every call of the part has to be such a yield*. With another one, a reader that
// belongs to the part could run a whole generator inside of one step.
func (proof *recursionProof) givesBetween(part *recursivePart) bool {
	return !slices.ContainsFunc(part.runs, func(run codeRun) bool { return !proof.analyzer.passesOn(run) })
}

// passesOn reports whether a generator runs another one, or itself, as what it
// passes on with yield*, behind an element of its own.
func (analyzer *Analyzer) passesOn(run codeRun) bool {
	if !run.direct || run.site.Kind != shimast.KindCallExpression || !makesGenerator(run.from) ||
		analyzer.calledGenerator(run.site) != run.code {
		return false
	}

	passed := withOuter(run.site).Parent

	return passed.Kind == shimast.KindYieldExpression && passed.AsYieldExpression().AsteriskToken != nil &&
		enclosingFunction(passed) == run.from && isBehindElement(passed, run.from)
}

// isBehindElement reports whether a generator has given an element whenever it
// comes to a node: a statement in front of it, in a block around it, cannot go on
// without a yield. restartOf looks for the opposite, a path without a yield, and
// misses the places that its search does not follow, such as the right side of
// && and the operand of a yield, so it proves nothing here.
func isBehindElement(node, generator *shimast.Node) bool {
	search := newPathSearch(func(node *shimast.Node) bool {
		return node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken == nil
	})

	for current := node; current != generator; current = current.Parent {
		if current.Parent.Kind == shimast.KindBlock && !search.inAll(statementsBefore(current)).falls {
			return true
		}
	}

	return false
}

// statementsBefore are the statements of a block that stand in front of one of them.
func statementsBefore(statement *shimast.Node) []*shimast.Node {
	statements := statement.Parent.AsBlock().Statements.Nodes

	return statements[:slices.Index(statements, statement)]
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
