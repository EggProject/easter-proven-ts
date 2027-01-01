package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// iteratedExpression is the expression whose elements a loop takes: the one behind
// of or in, or the receiver of forEach.
func iteratedExpression(loop *shimast.Node) *shimast.Node {
	if loop.Kind == shimast.KindCallExpression {
		return skipOuter(loop.Expression()).Expression()
	}

	return loop.Expression()
}

// endOfIteration decides whether taking the elements of a value ends. An array and
// a text end by their length, so only a list that grows is endless
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-%25arrayiteratorprototype%25.next).
func (prover *prover) endOfIteration(loop *shimast.Node) loopEnd {
	analyzer := prover.analyzer
	iterated := iteratedExpression(loop)
	current := analyzer.checker.GetTypeAtLocation(iterated)
	isList := current != nil && analyzer.isArrayLike(current)
	isText := hasTextType(current)

	switch {
	case loop.Kind == shimast.KindForInStatement:
		return prover.endOfKeys(loop, iterated)
	case !isList && analyzer.waitsForInput(loop):
		return waitingEnd(waitsOutside)
	case !isText && !isList:
		return prover.endOfTraversal(loop)
	default:
		return prover.endOfElements(loop, iterated)
	}
}

// endOfElements decides whether taking the elements of an array or of a text ends.
func (prover *prover) endOfElements(loop, iterated *shimast.Node) loopEnd {
	analyzer := prover.analyzer

	replaced := analyzer.replacedOperationOf(iterated, iteratorSymbol, nextName)

	switch {
	case replaced != "":
		return openEnd("the program can replace an operation of the built-in lists at " + replaced + ", so " +
			nodeText(prover.file, iterated) + " can have elements without an end")
	case hasTextType(analyzer.checker.GetTypeAtLocation(iterated)), loop.Kind == shimast.KindCallExpression,
		analyzer.growthIn(loop).keepsList(iterated), prover.endsAsTraversal(loop):
		return provenEnd()
	default:
		return openEnd(prover.growingList(iterated))
	}
}

// endsAsTraversal reports whether the traversal of a loop is judged and proven to end.
func (prover *prover) endsAsTraversal(loop *shimast.Node) bool {
	return len(prover.analyzer.traversalsOf(prover.file, loop)) > settings.EmptyLength &&
		prover.reasonOfTraversal(loop) == ""
}

// hasTextType reports whether a type is a text.
func hasTextType(current *shimchecker.Type) bool {
	return current != nil && current.Flags()&shimchecker.TypeFlagsStringLike != noFlags
}

// growingList is the reason for a list or a text that can get longer while a loop
// runs.
func (prover *prover) growingList(list *shimast.Node) string {
	if prover.analyzer.isPrimitive(list) {
		return nodeText(prover.file, list) + " can get longer while the loop runs"
	}

	return nodeText(prover.file, list) +
		" can get elements while the loop runs, from its body or from other code that holds the list"
}

// endOfTraversal decides whether taking the elements of a value ends that is no
// array and no text.
func (prover *prover) endOfTraversal(loop *shimast.Node) loopEnd {
	return openEnd(prover.reasonOfTraversal(loop))
}

// endOfKeys decides whether a for...in statement ends: it takes the names of the
// fields that an object has at its start, and a further one only when the body adds a field to
// this object.
func (prover *prover) endOfKeys(loop, iterated *shimast.Node) loopEnd {
	found := prover.analyzer.growthIn(loop)
	if found.keepsList(iterated) && !slices.ContainsFunc(found.written, func(place writtenPlace) bool {
		return place.object == nil || prover.analyzer.canMeet(place.object, iterated)
	}) {
		return provenEnd()
	}

	return openEnd(prover.growingList(iterated))
}

// keepsList reports whether a list that a loop takes once gets no element while
// the loop runs.
func (found *growth) keepsList(list *shimast.Node) bool {
	if found.analyzer.makesValue(list) {
		return true
	}

	symbol := found.analyzer.variableOf(list)
	if symbol == nil || outerAssertion(list) != nil {
		return found.keepsUnnamed() || found.enlargesOtherLists(list)
	}

	return found.keepsElements(symbol) || found.enlargesOtherLists(list)
}

// recordPatterns records the values that the patterns of a declaration read, as
// recordingReads does for an expression.
func (prover *prover) recordPatterns(list *shimast.Node) {
	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		if declaration.Name().Kind != shimast.KindIdentifier {
			prover.recordTargets(declaration.Name())
		}
	}
}

// recordTargets records the values that the names of a pattern, or the variable of a for...of,
// have got. No node names the field or the element that each one comes from, so it counts as
// one that can give something else in every round.
func (prover *prover) recordTargets(target *shimast.Node) {
	switch target.Kind {
	case shimast.KindVariableDeclarationList:
		for _, declaration := range target.AsVariableDeclarationList().Declarations.Nodes {
			prover.recordTargets(declaration.Name())
		}
	case shimast.KindObjectBindingPattern, shimast.KindArrayBindingPattern:
		for _, element := range target.Elements() {
			prover.recordTargets(element)
		}
	case shimast.KindBindingElement:
		if target.Name() != nil {
			prover.recordTargets(target.Name())
		}
	default:
		forEachTarget(target, prover.recordTarget)
	}
}

// recordTarget records the value of one variable. Whoever reads a field or an element again
// records its value then.
func (prover *prover) recordTarget(name *shimast.Node) {
	if name.Kind != shimast.KindIdentifier {
		return
	}

	if symbol := prover.symbolOf(name); symbol != nil {
		prover.reads = append(prover.reads, readValue{
			node: nil, read: prover.state.at(symbol), constants: noVariables, index: nil, missing: nil,
		})
	}
}

// recordingPattern is an evaluator of operators that records what a pattern gives its targets.
func (prover *prover) recordingPattern(evaluate func(node *shimast.Node) value) func(node *shimast.Node) value {
	return func(node *shimast.Node) value {
		result := evaluate(node)

		if assigned := assignedExpression(node); assigned != nil && isAssignedPattern(skipOuter(assigned)) {
			prover.recordTargets(assigned)
		}

		return result
	}
}

// readValue is what an expression gave while the prover ran, with the number of
// constants before it.
type readValue struct {
	// node is the expression, or nil for a name in a pattern.
	node *shimast.Node
	// index are the constants of a variable that says which element is read. No code
	// that the program does not show can change the variable, only the element.
	index map[string]bool
	// missing says that the element is missing whose length is read, as in lines[row].length. It is
	// nil for every other expression.
	missing   *smt.Term
	read      value
	constants int
}

// recordingReads is the evaluators of the expressions that read a list, an object
// or a variable outside of the function, or run other code: each one is recorded
// with its value.
func (prover *prover) recordingReads(
	evaluators map[shimast.Kind]func(node *shimast.Node) value,
) map[shimast.Kind]func(node *shimast.Node) value {
	for _, kind := range []shimast.Kind{
		shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression, shimast.KindCallExpression,
		shimast.KindNewExpression, shimast.KindAwaitExpression, shimast.KindIdentifier,
	} {
		if evaluate, found := evaluators[kind]; found {
			evaluators[kind] = prover.recordingRead(evaluate)
		}
	}

	evaluators[shimast.KindBinaryExpression] = prover.recordingPattern(evaluators[shimast.KindBinaryExpression])

	return evaluators
}

// recordingRead is an evaluator that records the value of each expression.
func (prover *prover) recordingRead(evaluate func(node *shimast.Node) value) func(node *shimast.Node) value {
	return func(node *shimast.Node) value {
		constants, index := len(prover.declarations), prover.indexConstants(node)
		result := evaluate(node)

		if node.Kind != shimast.KindIdentifier || prover.volatile[node.Text()] {
			prover.reads = append(prover.reads, readValue{
				node: node, read: result, constants: constants, index: index, missing: prover.missingElement(node),
			})
		}

		return result
	}
}

// missingElement is the condition that the element is missing whose length a node reads, or nil. The
// element is the last value that was recorded, because it is read just before its length.
func (prover *prover) missingElement(node *shimast.Node) *smt.Term {
	if !isLengthRead(node) || len(prover.reads) == settings.EmptyLength {
		return nil
	}

	element := skipOuter(node.Expression())

	before := &prover.reads[len(prover.reads)-singleMember]
	if element.Kind != shimast.KindElementAccessExpression || before.node == nil || skipOuter(before.node) != element {
		return nil
	}

	bound := smt.Affirmed(absentTerm(before.read))
	if !smt.JoinsAtLeast(bound, boundsOfIndex) {
		return nil
	}

	return &bound
}

// indexConstants are the constants of the variable of the function that an element
// access has as its index.
func (prover *prover) indexConstants(node *shimast.Node) map[string]bool {
	if node.Kind != shimast.KindElementAccessExpression {
		return nil
	}

	index := skipOuter(node.AsElementAccessExpression().ArgumentExpression)
	if index.Kind != shimast.KindIdentifier || prover.volatile[index.Text()] {
		return nil
	}

	current, found := prover.state.get(prover.symbolOf(index))
	if !found || !current.isScalar() {
		return nil
	}

	constants := map[string]bool{}
	addConstants(constants, current.term)
	addConstants(constants, absentTerm(current))

	return constants
}

// constantsOf are the constants of a value that is a number, a text or a boolean.
func (current *readValue) constantsOf() []string {
	read := current.read
	if !read.isScalar() {
		return nil
	}

	names := connectedConstants([]smt.Term{read.term, absentTerm(read)}, nil)
	constants := make([]string, settings.EmptyLength, len(names))

	for name := range names {
		index, _ := constantIndex(name)
		if index >= current.constants || isMemberRead(current.node) || current.node.Kind == shimast.KindIdentifier {
			constants = append(constants, name)
		}
	}

	slices.Sort(constants)

	return constants
}

// isMemberRead reports whether a node reads a field or an element.
func isMemberRead(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression || node.Kind == shimast.KindElementAccessExpression
}
