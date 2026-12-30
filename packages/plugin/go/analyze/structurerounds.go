package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// roundWays follows every way through a round of a loop, and says whether one of them comes to the
// next round without an expression that is asked for. A measure has to fall on each way that leads
// into a next round, and on no other
// (https://en.wikipedia.org/wiki/Loop_variant).
type roundWays struct {
	loop  *shimast.Node
	asked func(node *shimast.Node) bool
	// left are the statements that a break leaves before the expression ran.
	left map[*shimast.Node]bool
	// isContinued says that a continue starts the next round before the expression ran.
	isContinued bool
}

// everyWayRuns reports whether every round after which a loop goes on evaluates an expression that is
// asked for.
func everyWayRuns(loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	if condition := goesOnWhile(loop); condition != nil &&
		slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool { return evaluates(part, asked) }) {
		return true
	}

	if loop.Kind == shimast.KindForStatement {
		if step := loop.AsForStatement().Incrementor; step != nil && evaluates(step, asked) {
			return true
		}
	}

	return leadsOnlyThrough(loop.Statement(), loop, asked)
}

// leadsOnlyThrough reports whether every way from the start of a statement to its end, or to the next
// round of the loop around it, evaluates an expression that is asked for.
func leadsOnlyThrough(statement, loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	ways := &roundWays{loop: loop, asked: asked, left: map[*shimast.Node]bool{}, isContinued: false}

	return !ways.pass(statement) && !ways.isContinued
}

// leavesLoop reports whether a statement always leaves a loop.
func leavesLoop(statement, loop *shimast.Node) bool {
	return statement != nil && leadsOnlyThrough(statement, loop, func(*shimast.Node) bool { return false })
}

// pass reports whether a way that comes to a statement before the expression ran can come to the end
// of the statement in the same way.
func (ways *roundWays) pass(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindExpressionStatement, shimast.KindVariableStatement:
		return !evaluates(statement, ways.asked)
	case shimast.KindReturnStatement, shimast.KindThrowStatement:
		return false
	case shimast.KindBreakStatement, shimast.KindContinueStatement:
		ways.jump(statement)

		return false
	default:
		return ways.passNested(statement)
	}
}

// passNested is pass for a statement with others in it.
func (ways *roundWays) passNested(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindBlock:
		return ways.passAll(statement.AsBlock().Statements.Nodes)
	case shimast.KindIfStatement:
		return ways.passChoice(statement.AsIfStatement())
	case shimast.KindSwitchStatement:
		return ways.passSwitch(statement)
	case shimast.KindTryStatement:
		return ways.passTry(statement.AsTryStatement())
	case shimast.KindLabeledStatement:
		isPassed := ways.pass(statement.AsLabeledStatement().Statement)

		return isPassed || ways.left[statement]
	default:
		if isLoop(statement) || statement.Kind == shimast.KindForInStatement {
			// The loop need not have a round, but its body can start the next round of the outer one.
			ways.pass(statement.Statement())
		}

		return true
	}
}

func (ways *roundWays) passAll(statements []*shimast.Node) bool {
	for _, statement := range statements {
		if !ways.pass(statement) {
			return false
		}
	}

	return true
}

func (ways *roundWays) passChoice(choice *shimast.IfStatement) bool {
	if evaluates(choice.Expression, ways.asked) {
		return false
	}

	isPassed := ways.pass(choice.ThenStatement)

	return choice.ElseStatement == nil || ways.pass(choice.ElseStatement) || isPassed
}

// passSwitch follows each clause from its start: a way can jump to it. Only the last one comes to the
// end of the statement without a break.
func (ways *roundWays) passSwitch(statement *shimast.Node) bool {
	choice := statement.AsSwitchStatement()
	if evaluates(choice.Expression, ways.asked) {
		return false
	}

	isPassed, hasDefault := true, false

	for _, clause := range choice.CaseBlock.AsCaseBlock().Clauses.Nodes {
		isPassed = ways.passAll(clause.Statements())
		hasDefault = hasDefault || clause.Kind == shimast.KindDefaultClause
	}

	return isPassed || !hasDefault || ways.left[statement]
}

// passTry takes every place of the first block for one that can throw.
func (ways *roundWays) passTry(attempt *shimast.TryStatement) bool {
	isPassed := ways.pass(attempt.TryBlock)

	if attempt.CatchClause != nil {
		isPassed = ways.pass(attempt.CatchClause.AsCatchClause().Block) || isPassed
	}

	return (attempt.FinallyBlock == nil || ways.pass(attempt.FinallyBlock)) && isPassed
}

// jump notes where a break or a continue goes. One that leaves the loop starts no round.
func (ways *roundWays) jump(statement *shimast.Node) {
	if statement.Kind == shimast.KindContinueStatement {
		ways.isContinued = ways.isContinued || continuedLoop(statement) == ways.loop

		return
	}

	if target := brokenStatement(statement); target != nil {
		ways.left[target] = true
	}
}

// brokenStatement is the statement behind which a break goes on, or nil.
func brokenStatement(statement *shimast.Node) *shimast.Node {
	label := statement.AsBreakStatement().Label

	for node := statement.Parent; node != nil && !shimast.IsFunctionLike(node); node = node.Parent {
		if isLeftBy(node, label) {
			return node
		}
	}

	return nil
}

// isLeftBy reports whether a break with a label, or one without it, leaves a statement around it.
func isLeftBy(statement, label *shimast.Node) bool {
	if label != nil {
		return statement.Kind == shimast.KindLabeledStatement &&
			statement.AsLabeledStatement().Label.Text() == label.Text()
	}

	return isLoop(statement) || statement.Kind == shimast.KindForInStatement ||
		statement.Kind == shimast.KindSwitchStatement
}

// isDefinedIn reports whether a condition holds only when an expression that is asked for is not
// undefined.
func (found *structures) isDefinedIn(condition *shimast.Node, asked func(node *shimast.Node) bool) bool {
	for _, part := range conjunctsOf(condition) {
		if part = skipOuter(part); part.Kind == shimast.KindBinaryExpression && !asked(part) {
			part = found.comparedWithNothing(part.AsBinaryExpression(), shimast.KindExclamationEqualsEqualsToken,
				shimast.KindExclamationEqualsToken)
		}

		if part != nil && asked(part) {
			return true
		}
	}

	return false
}

// isMissingIn reports whether a condition holds always when an expression that is asked for is
// undefined.
func (found *structures) isMissingIn(condition *shimast.Node, asked func(node *shimast.Node) bool) bool {
	condition = skipOuter(condition)

	if condition.Kind == shimast.KindPrefixUnaryExpression {
		negation := condition.AsPrefixUnaryExpression()

		return negation.Operator == shimast.KindExclamationToken && asked(skipOuter(negation.Operand))
	}

	if condition.Kind != shimast.KindBinaryExpression {
		return false
	}

	comparison := condition.AsBinaryExpression()
	if comparison.OperatorToken.Kind == shimast.KindBarBarToken {
		return found.isMissingIn(comparison.Left, asked) || found.isMissingIn(comparison.Right, asked)
	}

	compared := found.comparedWithNothing(
		comparison, shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken,
	)

	return compared != nil && asked(compared)
}

// comparedWithNothing is the side of a comparison whose other side is undefined, or null for an
// operator that takes null and undefined for the same
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-islooselyequal), or nil.
func (found *structures) comparedWithNothing(
	comparison *shimast.BinaryExpression, strict, loose shimast.Kind,
) *shimast.Node {
	operator := comparison.OperatorToken.Kind

	isNothing := func(side *shimast.Node) bool {
		flags := found.analyzer.checker.GetTypeAtLocation(side).Flags()

		return flags&shimchecker.TypeFlagsUndefined != noFlags ||
			operator == loose && flags&shimchecker.TypeFlagsNull != noFlags
	}

	switch {
	case operator != strict && operator != loose:
		return nil
	case isNothing(comparison.Right):
		return skipOuter(comparison.Left)
	case isNothing(comparison.Left):
		return skipOuter(comparison.Right)
	default:
		return nil
	}
}

// filledList is the variable of a list that a condition proves to have an element, or nil.
func filledList(condition *shimast.Node) *shimast.Node {
	length := skipOuter(condition)
	if length.Kind == shimast.KindBinaryExpression {
		length = filledLength(length.AsBinaryExpression())
	}

	if length == nil || !accessedNameIs(length, lengthProperty) ||
		skipOuter(length.Expression()).Kind != shimast.KindIdentifier {
		return nil
	}

	return skipOuter(length.Expression())
}

// filledLength is the side of a comparison with a written number that holds only when this side,
// which is no negative number, is not 0, or nil.
func filledLength(comparison *shimast.BinaryExpression) *shimast.Node {
	operator, side, limit := comparison.OperatorToken.Kind, skipOuter(comparison.Left), skipOuter(comparison.Right)

	if side.Kind == shimast.KindNumericLiteral {
		side, limit = limit, side
		operator = turnedOperator(operator)
	}

	if limit.Kind != shimast.KindNumericLiteral {
		return nil
	}

	switch operator {
	case shimast.KindGreaterThanToken:
		return side
	case shimast.KindGreaterThanEqualsToken:
		if limit.Text() != zeroText {
			return side
		}
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		if limit.Text() == zeroText {
			return side
		}
	default:
	}

	return nil
}

const zeroText = "0"

// turnedOperator is the operator of a comparison whose sides change places.
func turnedOperator(operator shimast.Kind) shimast.Kind {
	switch operator {
	case shimast.KindLessThanToken:
		return shimast.KindGreaterThanToken
	case shimast.KindLessThanEqualsToken:
		return shimast.KindGreaterThanEqualsToken
	case shimast.KindGreaterThanToken:
		return shimast.KindLessThanToken
	case shimast.KindGreaterThanEqualsToken:
		return shimast.KindLessThanEqualsToken
	default:
		return operator
	}
}
