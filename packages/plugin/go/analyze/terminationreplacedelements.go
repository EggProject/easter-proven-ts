package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// shownCondition is a condition that was true, or false, on every way to a place.
type shownCondition struct {
	expression *shimast.Node
	isTrue     bool
}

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
	return slices.ContainsFunc(conditionsBefore(node), func(shown shownCondition) bool {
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
func conditionsBefore(node *shimast.Node) []shownCondition {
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
		return shownByLeaving(parent.AsBlock().Statements.Nodes, node)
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

// shownByLeaving are the conditions of the statements before one in a block whose branch
// leaves the block: they were false when the statement runs.
func shownByLeaving(statements []*shimast.Node, node *shimast.Node) []shownCondition {
	var shown []shownCondition

	for _, statement := range statements {
		if statement == node {
			break
		}

		if statement.Kind == shimast.KindIfStatement && leavesBlock(statement.AsIfStatement().ThenStatement) {
			shown = append(shown, shownCondition{expression: statement.AsIfStatement().Expression, isTrue: false})
		}
	}

	return shown
}

// leavesBlock reports whether a branch ends with a statement that goes on nowhere behind it
// in the block around it.
func leavesBlock(branch *shimast.Node) bool {
	if branch.Kind == shimast.KindBlock {
		statements := branch.AsBlock().Statements.Nodes

		return len(statements) > settings.EmptyLength && leavesBlock(statements[len(statements)-singleMember])
	}

	return slices.Contains([]shimast.Kind{
		shimast.KindReturnStatement, shimast.KindThrowStatement, shimast.KindBreakStatement,
		shimast.KindContinueStatement,
	}, branch.Kind)
}

// showsElement reports whether a condition that was true, or false, shows that a list has an
// element.
func (analyzer *Analyzer) showsElement(shown shownCondition, element elementOf) bool {
	condition := skipOuter(shown.expression)

	switch {
	case analyzer.lengthOwner(condition) == element.list:
		return shown.isTrue && element.index == settings.Zero
	case condition.Kind == shimast.KindPrefixUnaryExpression:
		operation := condition.AsPrefixUnaryExpression()

		return operation.Operator == shimast.KindExclamationToken &&
			analyzer.showsElement(shownCondition{expression: operation.Operand, isTrue: !shown.isTrue}, element)
	case condition.Kind == shimast.KindBinaryExpression:
		return analyzer.operatorShowsElement(shown, condition.AsBinaryExpression(), element)
	default:
		return false
	}
}

// operatorShowsElement is showsElement for an operator with two sides. A true && has two
// true sides, and a false || has two false ones.
func (analyzer *Analyzer) operatorShowsElement(
	shown shownCondition, sides *shimast.BinaryExpression, element elementOf,
) bool {
	eitherShows := func() bool {
		return analyzer.showsElement(shownCondition{expression: sides.Left, isTrue: shown.isTrue}, element) ||
			analyzer.showsElement(shownCondition{expression: sides.Right, isTrue: shown.isTrue}, element)
	}

	switch sides.OperatorToken.Kind {
	case shimast.KindAmpersandAmpersandToken:
		return shown.isTrue && eitherShows()
	case shimast.KindBarBarToken:
		return !shown.isTrue && eitherShows()
	default:
		return analyzer.showsLengthOtherThanZero(shown, sides, element) || analyzer.showsLengthAbove(shown, element)
	}
}

// showsLengthOtherThanZero reports whether a condition that was true, or false, shows that
// the length of a list is not 0.
func (analyzer *Analyzer) showsLengthOtherThanZero(
	shown shownCondition, sides *shimast.BinaryExpression, element elementOf,
) bool {
	switch sides.OperatorToken.Kind {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return !shown.isTrue && analyzer.comparesLengthWithZero(sides, element)
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return shown.isTrue && analyzer.comparesLengthWithZero(sides, element)
	default:
		return false
	}
}

// comparesLengthWithZero reports whether two sides are the length of a list and 0. That
// they differ shows the first element and no other.
func (analyzer *Analyzer) comparesLengthWithZero(sides *shimast.BinaryExpression, element elementOf) bool {
	return element.index == settings.Zero &&
		(analyzer.lengthOwner(sides.Left) == element.list && isZeroLiteral(sides.Right) ||
			analyzer.lengthOwner(sides.Right) == element.list && isZeroLiteral(sides.Left))
}

func isZeroLiteral(expression *shimast.Node) bool {
	number, isLiteral := literalNumber(expression)

	return isLiteral && number == settings.Zero
}

// showsLengthAbove reports whether a comparison that was true, or false, shows that the
// length of a list is above an index. A comparison that is false shows the opposite order,
// because neither a length nor a literal is NaN.
func (analyzer *Analyzer) showsLengthAbove(shown shownCondition, element elementOf) bool {
	sides := lessThan(skipOuter(shown.expression))
	if sides.smaller == nil {
		return false
	}

	least, length, canBeEqual := sides.smaller, sides.larger, sides.canBeEqual
	if !shown.isTrue {
		least, length, canBeEqual = sides.larger, sides.smaller, !sides.canBeEqual
	}

	number, isLiteral := literalNumber(least)

	return isLiteral && analyzer.lengthOwner(length) == element.list &&
		(number > element.index || number == element.index && !canBeEqual)
}

// keepsEveryElement reports whether every use of a list from a condition to an end is
// known to take no element away. A form that is not named here counts as one that does.
func (analyzer *Analyzer) keepsEveryElement(list *shimast.Symbol, condition *shimast.Node, end int) bool {
	return !slices.ContainsFunc(analyzer.usesOf(list), func(use *shimast.Node) bool {
		return use.End() > condition.Pos() && use.Pos() < end && !analyzer.takesNoElement(use)
	})
}

func (analyzer *Analyzer) takesNoElement(use *shimast.Node) bool {
	use = withOuter(use)
	access := use.Parent

	switch access.Kind {
	case shimast.KindElementAccessExpression:
		return access.Expression() == use && callOf(access) == nil && (!isWriteTarget(access) ||
			analyzer.givesNumber(access.AsElementAccessExpression().ArgumentExpression))
	case shimast.KindPropertyAccessExpression:
		call := callOf(access)
		if call == nil {
			return !isWriteTarget(access)
		}

		return call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
			slices.Contains(methodsThatTakeNothing(), access.Name().Text())
	default:
		return false
	}
}

// methodsThatTakeNothing are methods of a list that leave every element in it. What a
// callback does with the list is a use of its own.
func methodsThatTakeNothing() []string {
	return append([]string{pushMethod, unshiftMethod, sliceMethod, includesMethod, indexOfMethod}, callbackMethods()...)
}
