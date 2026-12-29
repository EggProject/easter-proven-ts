package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// traversal is a place that reads an iterable to its end. A place that reads only
// some elements ends when each step does, and every function is proven to end.
type traversal struct {
	// node is where a message about it stands.
	node *shimast.Node
	// iterable is the expression whose elements are read, or the pattern when no
	// expression names them.
	iterable *shimast.Node
	// whole is the statement or the expression that holds the traversal with the
	// code that runs between two elements.
	whole *shimast.Node
	// what names the traversal in a message.
	what string
	// code runs between two elements: the body of a loop, a callback.
	code []*shimast.Node
	// keys are the names in the code that stand for the key of the element.
	keys []*shimast.Node
	// values are the parameters of the code that stand for the iterable itself.
	values []*shimast.Node
	// waits says that other code runs between two elements although none is
	// written there.
	waits bool
	// isShared says that the code gets the iterable itself under a name that is not known.
	isShared bool
}

// suggestions of the messages about a traversal.
const (
	// addsElement is part of every reason about a collection that can grow.
	addsElement = "can add an element to "

	// endlessWork ends every suggestion.
	endlessWork = "work that is endless on purpose belongs into " + settings.RunForever + " of " +
		settings.LibraryPackage

	copySuggestion = "read a copy that nothing else holds, such as [...values], or stop at a limit that the loop " +
		"counts to; " + endlessWork
	generatorSuggestion = "leave the traversal on a condition that is met for certain, or let the generator end; " +
		endlessWork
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

		analyzer.checkStart(file, node)
		analyzer.checkForever(file, node)

		node.ForEachChild(visit)

		return false
	}
	file.AsNode().ForEachChild(visit)
}

// checkStart reports a generator that starts itself again before its first
// element.
func (analyzer *Analyzer) checkStart(file *shimast.SourceFile, node *shimast.Node) {
	if !shimast.IsFunctionLike(node) || node.Body() == nil || !makesGenerator(node) {
		return
	}

	restart := analyzer.restartOf(node)
	if restart == nil {
		return
	}

	analyzer.reportRepetition(file, restart, &diagnostic.RepetitionReport{
		Location: analyzer.location(file, restart), Function: functionName(node),
		Repetition: "one step of " + functionName(node), MustWait: false,
		Reason: "the generator " + functionName(node) + " starts itself again here before it has given an element, " +
			"and nothing proves that this recursion ends",
		Suggestion: "give an element before the generator starts itself again, or stop the recursion on a value that " +
			"gets smaller; " + endlessWork,
	})
}

func (analyzer *Analyzer) checkTraversal(file *shimast.SourceFile, found *traversal) {
	reason := analyzer.endOfTraversal(found)
	if reason == "" || analyzer.endingLoops[found.whole] {
		return
	}

	analyzer.reportRepetition(file, found.node, &diagnostic.RepetitionReport{
		Location: analyzer.location(file, found.node), Function: enclosingName(found.node), Repetition: found.what,
		MustWait: false, Reason: reason, Suggestion: suggestionFor(reason),
	})
}

// suggestionFor names a way out: a copy for a collection that other code can
// change, a condition for every other traversal.
func suggestionFor(reason string) string {
	if strings.Contains(reason, addsElement) {
		return copySuggestion
	}

	return generatorSuggestion
}

// reportRepetition reports code whose end is not proven.
func (analyzer *Analyzer) reportRepetition(
	file *shimast.SourceFile,
	node *shimast.Node,
	report *diagnostic.RepetitionReport,
) {
	analyzer.report(file, node, diagnostic.Unproven, report.Format())
}

// enclosingName names the function around a node for a message.
func enclosingName(node *shimast.Node) string {
	if function := outerFunction(node); function != nil {
		return functionName(function)
	}

	return moduleTopLevel
}

// endOfTraversal is why a traversal may not come to its end, or "" when it is
// proven to.
func (analyzer *Analyzer) endOfTraversal(found *traversal) string {
	search := &traversalSearch{
		analyzer: analyzer, whole: found.whole, code: found.code,
		others:     found.waits || analyzer.runsOthers(found.code, found.whole),
		generators: map[*shimast.Node]bool{}, present: analyzer.presentKeys(found.keys),
		reader: nil, lent: map[*shimast.Symbol]*shimast.Node{},
		isShared: found.isShared, started: nil,
	}

	for _, name := range found.values {
		if name.Symbol() != nil {
			search.lent[name.Symbol()] = found.iterable
		}
	}

	return search.endOf(found.iterable)
}

// reasonOfTraversal is why the traversal of a for...of statement, or of a call of
// forEach, may not come to its end, or "" when it is proven to.
func (prover *prover) reasonOfTraversal(statement *shimast.Node) string {
	for _, found := range prover.analyzer.traversalsOf(prover.file, statement) {
		if reason := prover.analyzer.endOfTraversal(found); reason != "" {
			return reason
		}
	}

	return ""
}

// traversalsOf are the places where a node itself reads an iterable to its end.
func (analyzer *Analyzer) traversalsOf(file *shimast.SourceFile, node *shimast.Node) []*traversal {
	switch node.Kind {
	case shimast.KindForOfStatement:
		return analyzer.loopTraversals(file, node)
	case shimast.KindSpreadElement:
		return spreadTraversal(file, node)
	case shimast.KindArrayBindingPattern:
		return patternTraversal(file, node)
	case shimast.KindArrayLiteralExpression:
		return targetTraversal(file, node)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return analyzer.callTraversals(file, node)
	case shimast.KindJsxExpression:
		return analyzer.elementTraversal(file, node)
	default:
		return nil
	}
}

// loopTraversals is the traversal of a for...of statement that can read more than
// one element without an end.
func (analyzer *Analyzer) loopTraversals(file *shimast.SourceFile, statement *shimast.Node) []*traversal {
	if analyzer.waitsForInput(statement) || analyzer.leavesFirstRound(statement) ||
		analyzer.yieldsInEveryRound(statement) {
		return nil
	}

	return []*traversal{analyzer.loopTraversal(file, statement)}
}

// spreadTraversal is the traversal of a spread that is read, and not the rest
// element of a pattern.
func spreadTraversal(file *shimast.SourceFile, spread *shimast.Node) []*traversal {
	if isAssignmentTarget(spread.Parent) {
		return nil
	}

	iterable := spread.Expression()

	return []*traversal{traversalOf(spread, iterable, "the spread of "+nodeText(file, iterable))}
}

// traversalOf is a traversal without code between two elements.
func traversalOf(node, iterable *shimast.Node, what string) *traversal {
	return &traversal{
		node: node, iterable: iterable, whole: iterable, what: what, code: nil, keys: nil, values: nil, waits: false,
		isShared: false,
	}
}

// loopTraversal is the traversal of a for...of statement.
func (analyzer *Analyzer) loopTraversal(file *shimast.SourceFile, statement *shimast.Node) *traversal {
	loop := statement.AsForInOrOfStatement()

	return &traversal{
		node: loop.Expression, iterable: loop.Expression, whole: statement,
		what: "the for...of over " + nodeText(file, loop.Expression),
		code: codeOfRound(statement), keys: analyzer.keysOfLoop(statement), values: nil,
		waits: isForAwait(statement), isShared: false,
	}
}

// codeOfRound is the code that a for...of statement runs between two elements: the target in
// its head, whose defaults and accessors run too, and its body.
func codeOfRound(statement *shimast.Node) []*shimast.Node {
	loop := statement.AsForInOrOfStatement()

	return []*shimast.Node{loop.Initializer, loop.Statement}
}

// waitsForInput reports whether a statement is a for await over anything but what a
// generator of the project gives: its input can be endless, and the rules for loops
// say so. A generator of the project is read like in a for...of, except that other
// code runs between two elements.
func (analyzer *Analyzer) waitsForInput(statement *shimast.Node) bool {
	if !isForAwait(statement) {
		return false
	}

	iterable := skipOuter(statement.Expression())

	return iterable.Kind != shimast.KindCallExpression || analyzer.calledGenerator(iterable) == nil
}

// leavesFirstRound reports whether the body of a loop never comes to a second
// round, so that at most one element is read.
func (analyzer *Analyzer) leavesFirstRound(loop *shimast.Node) bool {
	return analyzer.inEveryRound(loop, func(*shimast.Node) bool { return false })
}

// patternTraversal is the traversal of a pattern with a rest element, such as
// const [first, ...others] = values.
func patternTraversal(file *shimast.SourceFile, pattern *shimast.Node) []*traversal {
	elements := pattern.AsBindingPattern().Elements.Nodes
	if len(elements) == settings.EmptyLength {
		return nil
	}

	last := elements[len(elements)-singleMember]
	if last.Kind != shimast.KindBindingElement || last.AsBindingElement().DotDotDotToken == nil {
		return nil
	}

	iterable := pattern
	if parent := pattern.Parent; parent.Kind == shimast.KindVariableDeclaration && parent.Initializer() != nil {
		iterable = parent.Initializer()
	}

	return []*traversal{traversalOf(last, iterable, "the pattern "+nodeText(file, pattern))}
}

// targetTraversal is patternTraversal for the pattern of an assignment.
func targetTraversal(file *shimast.SourceFile, literal *shimast.Node) []*traversal {
	elements := literal.AsArrayLiteralExpression().Elements.Nodes
	if len(elements) == settings.EmptyLength || !isAssignmentTarget(literal) {
		return nil
	}

	last := elements[len(elements)-singleMember]
	if last.Kind != shimast.KindSpreadElement {
		return nil
	}

	iterable := literal
	if parent := withOuter(literal).Parent; parent.Kind == shimast.KindBinaryExpression &&
		!isDefaultInPattern(parent) {
		iterable = parent.AsBinaryExpression().Right
	}

	return []*traversal{traversalOf(last, iterable, "the pattern "+nodeText(file, literal))}
}

// isDefaultInPattern reports whether an assignment only gives a default value to a part
// of a pattern: the outer pattern gives the value that is read.
func isDefaultInPattern(assignment *shimast.Node) bool {
	switch parent := withOuter(assignment).Parent; parent.Kind {
	case shimast.KindPropertyAssignment:
		return isAssignmentTarget(parent.Parent)
	case shimast.KindArrayLiteralExpression:
		return isAssignmentTarget(parent)
	default:
		return false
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

// runsOthers reports whether other code than the one that is written runs between
// two elements: everything that waits can go on at an await that another round follows. At a
// yield the reader of the generator runs; each step ends before it, and the traversal of
// the reader looks at both.
func (analyzer *Analyzer) runsOthers(code []*shimast.Node, whole *shimast.Node) bool {
	return slices.ContainsFunc(code, func(part *shimast.Node) bool {
		return holdsOutsideFunctions(part, func(node *shimast.Node) bool {
			return node.Kind == shimast.KindAwaitExpression && !analyzer.leavesBehind(node, whole) || isForAwait(node) ||
				node.Kind == shimast.KindVariableDeclarationList &&
					node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
		})
	})
}

// leavesBehind reports whether every path behind an expression leaves the loop around it, so
// that no further round comes. A jump that another statement than this loop catches is not
// followed.
func (analyzer *Analyzer) leavesBehind(expression, loop *shimast.Node) bool {
	if loop == nil || !isLoop(loop) {
		return false
	}

	search := analyzer.newPathSearch(func(*shimast.Node) bool { return false })

	for current := expression; current != loop; current = current.Parent {
		switch around := current.Parent; around.Kind {
		case shimast.KindReturnStatement, shimast.KindThrowStatement:
			return analyzer.reachesLoop(around, loop)
		case shimast.KindBlock:
			statements := around.Statements()

			behind := search.inAll(statements[slices.Index(statements, current)+singleArgument:])
			if len(behind.continues) != settings.EmptyLength || slices.ContainsFunc(slices.Collect(maps.Keys(behind.breaks)),
				func(left *shimast.Node) bool { return !isInside(loop, left) }) {
				return false
			}

			if !behind.falls {
				return analyzer.reachesLoop(around, loop)
			}
		case shimast.KindIfStatement:
			if around.Expression() == current {
				return false
			}
		case shimast.KindTryStatement, shimast.KindCatchClause, shimast.KindSwitchStatement, shimast.KindCaseClause,
			shimast.KindDefaultClause:
			return false
		default:
			if isLoop(around) && around != loop {
				return false
			}
		}
	}

	return false
}

// reachesLoop reports whether nothing between a statement and a loop around it catches an error or
// runs more code when a jump leaves the loop.
func (*Analyzer) reachesLoop(statement, loop *shimast.Node) bool {
	for around := statement.Parent; around != loop; around = around.Parent {
		if around.Kind == shimast.KindTryStatement || isLoop(around) || around.Kind == shimast.KindSwitchStatement {
			return false
		}
	}

	return true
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
