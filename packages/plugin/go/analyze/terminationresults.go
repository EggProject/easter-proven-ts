package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file decides which results of operators are the same in every round of a loop: an
// operator that converts no object gives the same result for the same operands, and a choice
// gives the same value when its condition and both of its sides do.

// choicesOf are the expressions of which a choice gives one: the sides of ?:, || and ??. It is
// nil for every other expression.
func choicesOf(expression *shimast.Node) []*shimast.Node {
	switch expression.Kind {
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return []*shimast.Node{choice.WhenTrue, choice.WhenFalse}
	case shimast.KindBinaryExpression:
		choice := expression.AsBinaryExpression()

		switch choice.OperatorToken.Kind {
		case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
			return []*shimast.Node{choice.Left, choice.Right}
		default:
			return nil
		}
	default:
		return nil
	}
}

// keepsCondition reports whether a choice takes the same side in every round.
func (found *growth) keepsCondition(choice *shimast.Node) bool {
	if choice.Kind == shimast.KindConditionalExpression {
		return found.keepsValue(skipOuter(choice.AsConditionalExpression().Condition))
	}

	return found.keepsValue(skipOuter(choice.AsBinaryExpression().Left))
}

// keepsResult reports whether an operator gives the same result in every round.
func (found *growth) keepsResult(expression *shimast.Node) bool {
	keeps := func(operand *shimast.Node) bool { return found.keepsValue(skipOuter(operand)) }

	if choices := choicesOf(expression); len(choices) > settings.EmptyLength {
		return found.keepsCondition(expression) && all(choices, keeps)
	}

	switch expression.Kind {
	case shimast.KindPrefixUnaryExpression:
		operand := expression.AsPrefixUnaryExpression().Operand

		return keeps(operand) && operatorRunsNoCode(expression, found.isPlainOperand(operand))
	case shimast.KindBinaryExpression:
		operation := expression.AsBinaryExpression()

		return keeps(operation.Left) && keeps(operation.Right) && found.convertsNothing(operation)
	default:
		return false
	}
}

// operatorRunsNoCode reports whether an operator in front of an operand writes nothing and runs no
// code of it.
func operatorRunsNoCode(expression *shimast.Node, isPlain bool) bool {
	operator := expression.AsPrefixUnaryExpression().Operator

	return operator == shimast.KindExclamationToken || operator == shimast.KindMinusToken && isPlain
}

// convertsNothing reports whether an operator writes nothing and runs no code of its operands: it
// compares them as they are, or both are numbers, texts or booleans.
func (found *growth) convertsNothing(operation *shimast.BinaryExpression) bool {
	switch operation.OperatorToken.Kind {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		return true
	case shimast.KindPlusToken, shimast.KindMinusToken, shimast.KindAsteriskToken, shimast.KindSlashToken,
		shimast.KindPercentToken, shimast.KindLessThanToken, shimast.KindLessThanEqualsToken,
		shimast.KindGreaterThanToken, shimast.KindGreaterThanEqualsToken:
		return found.isPlainOperand(operation.Left) && found.isPlainOperand(operation.Right)
	default:
		return false
	}
}

// isPlainOperand reports whether an operand is a number, a text or a boolean, also behind a type
// that an assertion gives.
func (found *growth) isPlainOperand(operand *shimast.Node) bool {
	return found.analyzer.isPrimitive(operand) && !found.analyzer.canBeObject(operand)
}
