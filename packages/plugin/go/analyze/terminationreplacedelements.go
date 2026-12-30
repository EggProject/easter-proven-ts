package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// elementOf is an element that a list has to have.
type elementOf struct {
	list  *shimast.Symbol
	index float64
}

// replacesElement reports whether a write at a number that the code names stands where a
// list is proven to have this element: a condition in front of it shows a length above the
// number, and nothing between the two can take an element away. Then the write puts
// another value into the element and adds none.
func (analyzer *Analyzer) replacesElement(target *shimast.Node, list *shimast.Symbol) bool {
	index, isLiteral := literalNumber(target.AsElementAccessExpression().ArgumentExpression)
	if !isLiteral {
		return false
	}

	element, end := elementOf{list: list, index: index}, endOfStatement(target)

	// The right side of the write runs before it, so the whole statement stands between.
	for node := target; node.Parent != nil && !shimast.IsFunctionLike(node.Parent); node = node.Parent {
		end = max(end, endOfRepetition(node))

		if analyzer.isShownBefore(node, element, end) {
			return true
		}
	}

	return false
}

// isShownBefore reports whether a condition directly in front of a node shows an element
// that nothing takes away up to an end.
func (analyzer *Analyzer) isShownBefore(node *shimast.Node, element elementOf, end int) bool {
	return slices.ContainsFunc(analyzer.conditionsBefore(node), func(shown shownCondition) bool {
		return analyzer.showsElement(shown, element) && analyzer.keepsEveryElement(element.list, shown.expression, end)
	})
}

// endOfRepetition is the end of a loop: a round of it runs after the round before, so all
// of the loop stands in front of a write in it. For every other node it is the start of the
// file, which moves no end.
func endOfRepetition(node *shimast.Node) int {
	if _, repeats := loopKinds()[node.Kind]; repeats {
		return node.End()
	}

	return settings.StartOfText
}

// endOfStatement is the end of the statement around a write.
func endOfStatement(target *shimast.Node) int {
	node := target
	for node.Parent != nil && !isStatement(node) {
		node = node.Parent
	}

	return node.End()
}

// conditionsBefore are the conditions directly in front of a node that decide whether it
// runs: that of the statement or the operator around it, and those of the statements
// before it that leave the block.
func (analyzer *Analyzer) conditionsBefore(node *shimast.Node) []shownCondition {
	switch parent := node.Parent; parent.Kind {
	case shimast.KindIfStatement:
		branches := parent.AsIfStatement()

		return shownInBranch(node, branches.Expression, branches.ThenStatement, branches.ElseStatement)
	case shimast.KindConditionalExpression:
		branches := parent.AsConditionalExpression()

		return shownInBranch(node, branches.Condition, branches.WhenTrue, branches.WhenFalse)
	case shimast.KindForStatement, shimast.KindWhileStatement:
		return shownInBranch(node, guardOf(parent), parent.Statement(), nil)
	case shimast.KindBinaryExpression:
		return shownByOperator(node, parent.AsBinaryExpression())
	case shimast.KindBlock:
		return analyzer.shownByLeaving(parent.AsBlock().Statements.Nodes, node)
	case shimast.KindCaseClause, shimast.KindDefaultClause:
		return analyzer.shownByLeaving(parent.Statements(), node)
	default:
		return nil
	}
}

// shownByOperator are the conditions for the right side of an operator: the left one of &&
// was true, and that of || was false.
func shownByOperator(node *shimast.Node, sides *shimast.BinaryExpression) []shownCondition {
	switch sides.OperatorToken.Kind {
	case shimast.KindAmpersandAmpersandToken:
		return shownInBranch(node, sides.Left, sides.Right, nil)
	case shimast.KindBarBarToken:
		return shownInBranch(node, sides.Left, nil, sides.Right)
	default:
		return nil
	}
}

// shownInBranch is the condition of a branch, or nothing for a node that is none and
// where no condition stands.
func shownInBranch(node, condition, whenTrue, whenFalse *shimast.Node) []shownCondition {
	switch {
	case condition == nil:
		return nil
	case node == whenTrue:
		return []shownCondition{{expression: condition, isTrue: true}}
	case node == whenFalse:
		return []shownCondition{{expression: condition, isTrue: false}}
	default:
		return nil
	}
}

// shownByLeaving are the conditions of the statements before one in a block of which one branch
// goes on nowhere in the block: the statement runs only behind the other branch.
func (analyzer *Analyzer) shownByLeaving(statements []*shimast.Node, node *shimast.Node) []shownCondition {
	search := analyzer.newPathSearch(func(*shimast.Node) bool { return false })
	leaves := func(branch *shimast.Node) bool { return !search.in(branch).falls }

	var shown []shownCondition

	for _, statement := range statements {
		if statement == node {
			break
		}

		shown = append(shown, shownBehind(statement, leaves)...)
	}

	return shown
}

// showsElement reports whether a condition that was true, or false, shows that a list has an
// element.
func (analyzer *Analyzer) showsElement(shown shownCondition, element elementOf) bool {
	return slices.ContainsFunc(factsOf(shown), func(fact shownFact) bool {
		read := fact.lengthAbove(element.index, isLiteralAtLeast)

		return read != nil && analyzer.lengthOwner(read) == element.list
	})
}

// keepsEveryElement reports whether every use of a list from a condition to an end is
// known to take no element away. A form that is not named here counts as one that does.
func (analyzer *Analyzer) keepsEveryElement(list *shimast.Symbol, condition *shimast.Node, end int) bool {
	return !slices.ContainsFunc(analyzer.usesOf(list), func(use *shimast.Node) bool {
		return use.End() > condition.Pos() && use.Pos() < end && !analyzer.takesNoElement(use)
	})
}

// takesNoElement reports whether a use of a list leaves every element in it.
func (analyzer *Analyzer) takesNoElement(use *shimast.Node) bool {
	use = withOuter(use)
	access := use.Parent

	switch access.Kind {
	case shimast.KindSpreadElement:
		// In a pattern, ...list gives the variable another list.
		return !isWriteTarget(use)
	case shimast.KindForOfStatement:
		return access.Expression() == use
	case shimast.KindElementAccessExpression:
		return access.Expression() == use && callOf(access) == nil && (!isWriteTarget(access) ||
			analyzer.givesNumber(access.AsElementAccessExpression().ArgumentExpression))
	case shimast.KindPropertyAccessExpression:
		return analyzer.memberTakesNothing(access)
	default:
		return false
	}
}

// memberTakesNothing is takesNoElement for a member of the list that is read or called.
func (analyzer *Analyzer) memberTakesNothing(access *shimast.Node) bool {
	call := callOf(access)
	if call == nil {
		return !isWriteTarget(access)
	}

	return call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
		slices.Contains(methodsThatTakeNothing(), access.Name().Text())
}

// methodsThatTakeNothing are methods of a list that leave every element in it. What a
// callback does with the list is a use of its own.
func methodsThatTakeNothing() []string {
	return append([]string{pushMethod, unshiftMethod, sliceMethod, includesMethod, indexOfMethod}, callbackMethods()...)
}
