package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// extent says how many elements a traversal reads.
type extent int

const (
	// toTheEnd reads until the iterator has no further element.
	toTheEnd extent = iota
	// someElements reads as many as the code states or its consumer asks for: a
	// pattern without a rest element, and yield*.
	someElements
)

// traversal is a place that reads the elements of an iterable.
type traversal struct {
	// node is where a message about it stands.
	node *shimast.Node
	// iterable is the expression whose elements are read, or the pattern when no
	// expression names them.
	iterable *shimast.Node
	// what names the traversal in a message.
	what string
	// code runs between two elements: the body of a loop, a callback.
	code []*shimast.Node
	// keys are the names in the code that stand for the key of the element.
	keys   []*shimast.Node
	extent extent
}

// suggestions of the messages about a traversal.
const (
	copySuggestion = "read a copy that nothing else holds, such as [...values], or stop at a limit that the loop " +
		"counts to; work that is endless on purpose belongs into runForever of " + settings.LibraryPackage
	generatorSuggestion = "leave the traversal on a condition that is met for certain, or let the generator end; work " +
		"that is endless on purpose belongs into runForever of " + settings.LibraryPackage
)

// checkTraversals reports every place in a file that reads an iterable and is
// not proven to come to its end, and every call of runForever whose round
// breaks a rule. It runs when every function has been analysed.
func (analyzer *Analyzer) checkTraversals(file *shimast.SourceFile) {
	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if isTypeNode(node) {
			return false
		}

		for _, found := range analyzer.traversalsOf(file, node) {
			analyzer.checkTraversal(file, found)
		}

		node.ForEachChild(visit)

		return false
	}
	file.AsNode().ForEachChild(visit)
}

func (analyzer *Analyzer) checkTraversal(file *shimast.SourceFile, found traversal) {
	reason := analyzer.endOfTraversal(found)
	if reason == "" {
		return
	}

	analyzer.reportRepetition(file, found.node, &diagnostic.RepetitionReport{
		Location: analyzer.location(file, found.node), Function: enclosingName(found.node), Repetition: found.what,
		State: "", Reason: reason, Suggestion: generatorSuggestion,
	})
}

// reportRepetition reports code that never comes to its end, or whose end is not
// proven.
func (analyzer *Analyzer) reportRepetition(
	file *shimast.SourceFile,
	node *shimast.Node,
	report *diagnostic.RepetitionReport,
) {
	analyzer.report(file, node, report.Code(), report.Format())
}

// enclosingName names the function around a node for a message.
func enclosingName(node *shimast.Node) string {
	if function := enclosingFunction(node); function != nil {
		return functionName(function)
	}

	return moduleTopLevel
}

// endOfTraversal is why a traversal may not come to its end, or "" when it is
// proven to.
func (analyzer *Analyzer) endOfTraversal(found traversal) string {
	search := &traversalSearch{
		analyzer: analyzer, code: found.code, others: runsOthers(found.code), generators: map[*shimast.Node]bool{},
		present: analyzer.presentKeys(found.keys),
	}

	if found.extent == someElements {
		return search.nextOf(found.iterable)
	}

	return search.endOf(found.iterable)
}

// traversalEnds reports whether the traversal of a for...of statement comes to
// its end, and otherwise why that is not proven. The value of the iterable does
// not say it: it does not know who else holds the iterable.
func (prover *prover) traversalEnds(statement *shimast.Node, _ value) (bool, string) {
	reason := prover.analyzer.endOfTraversal(prover.analyzer.loopTraversal(prover.file, statement))

	return reason == "", reason
}

// loopTraversal is the traversal of a for...of statement.
func (analyzer *Analyzer) loopTraversal(file *shimast.SourceFile, statement *shimast.Node) traversal {
	loop := statement.AsForInOrOfStatement()

	return traversal{
		node: loop.Expression, iterable: loop.Expression,
		what: "the for...of over " + nodeText(file, loop.Expression),
		code: []*shimast.Node{loop.Initializer, loop.Statement}, keys: analyzer.keysOfLoop(statement), extent: toTheEnd,
	}
}

// traversalsOf are the traversals that a node itself makes.
func (analyzer *Analyzer) traversalsOf(file *shimast.SourceFile, node *shimast.Node) []traversal {
	switch node.Kind {
	case shimast.KindForOfStatement:
		if isForAwait(node) {
			return nil
		}

		return []traversal{analyzer.loopTraversal(file, node)}
	case shimast.KindSpreadElement:
		if isAssignmentTarget(node.Parent) {
			return nil
		}

		return []traversal{{
			node: node, iterable: node.Expression(), what: "the spread of " + nodeText(file, node.Expression()),
			code: nil, keys: nil, extent: toTheEnd,
		}}
	default:
		return nil
	}
}

// isAssignmentTarget reports whether an array or an object literal is the
// pattern of an assignment, so that its parts are written and not read.
func isAssignmentTarget(literal *shimast.Node) bool {
	for {
		literal = withOuter(literal)

		parent := literal.Parent
		if parent == nil {
			return false
		}

		switch parent.Kind {
		case shimast.KindBinaryExpression:
			expression := parent.AsBinaryExpression()

			return expression.OperatorToken.Kind == shimast.KindEqualsToken && expression.Left == literal
		case shimast.KindForOfStatement, shimast.KindForInStatement:
			return parent.AsForInOrOfStatement().Initializer == literal
		case shimast.KindPropertyAssignment, shimast.KindSpreadAssignment:
			literal = parent.Parent
		case shimast.KindArrayLiteralExpression, shimast.KindSpreadElement:
			literal = parent
		default:
			return false
		}
	}
}

// runsOthers reports whether other code than the one that is written runs
// between two elements: the caller of a generator at a yield, and everything
// that waits at an await.
func runsOthers(code []*shimast.Node) bool {
	return slices.ContainsFunc(code, func(part *shimast.Node) bool {
		return holdsOutsideFunctions(part, func(node *shimast.Node) bool {
			return node.Kind == shimast.KindYieldExpression || node.Kind == shimast.KindAwaitExpression ||
				isForAwait(node) || node.Kind == shimast.KindVariableDeclarationList &&
				node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
		})
	})
}

// holdsOutsideFunctions reports whether a node or one below it is accepted,
// without those in a function that is written there.
func holdsOutsideFunctions(node *shimast.Node, accepts func(node *shimast.Node) bool) bool {
	if node == nil || shimast.IsFunctionLike(node) {
		return false
	}

	if accepts(node) {
		return true
	}

	found := false

	node.ForEachChild(func(part *shimast.Node) bool {
		found = holdsOutsideFunctions(part, accepts)

		return found
	})

	return found
}
