package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// leavesLoop reports whether a statement always leaves a loop.
func (found *structures) leavesLoop(statement, loop *shimast.Node) bool {
	return statement != nil && found.analyzer.everyWay().leavesLoop(statement, loop)
}

// continues reports whether a statement can start the next round of a loop.
func (found *structures) continues(statement, loop *shimast.Node) bool {
	return found.analyzer.everyWay().in(statement).continues[loop]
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
