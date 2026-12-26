package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

func (run *execution) evaluateBinary(node *shimast.Node) (executedValue, bool) {
	expression := node.AsBinaryExpression()

	switch operator := expression.OperatorToken.Kind; operator {
	case shimast.KindEqualsToken:
		return run.evaluateAssignment(expression)
	case shimast.KindCommaToken:
		if left, known := run.evaluate(expression.Left); !known {
			return left, false
		}

		return run.evaluate(expression.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		return run.evaluateLogical(expression)
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		return run.evaluateEquality(expression)
	default:
		return run.evaluateOperator(expression)
	}
}

func (run *execution) evaluateAssignment(expression *shimast.BinaryExpression) (executedValue, bool) {
	pattern := skipOuter(expression.Left)
	if pattern.Kind == shimast.KindArrayLiteralExpression {
		assigned, known := run.evaluate(expression.Right)

		return assigned, known && run.assignElements(pattern, assigned)
	}

	place, known := run.placeOf(expression.Left)
	if !known {
		return unknownExecuted(), false
	}

	assigned, known := run.evaluate(expression.Right)
	if known {
		place.write(assigned)
	}

	return assigned, known
}

func (run *execution) evaluateLogical(expression *shimast.BinaryExpression) (executedValue, bool) {
	left, known := run.evaluate(expression.Left)
	if !known {
		return left, false
	}

	truth := left.truth()
	if !truth.isKnown {
		return run.stop()
	}

	var isEnough bool

	switch expression.OperatorToken.Kind {
	case shimast.KindAmpersandAmpersandToken:
		isEnough = !truth.isTrue
	case shimast.KindBarBarToken:
		isEnough = truth.isTrue
	default:
		isEnough = left.kind != undefinedKind && left.kind != nullKind
	}

	if isEnough {
		return left, true
	}

	return run.evaluate(expression.Right)
}

func (run *execution) evaluateEquality(expression *shimast.BinaryExpression) (executedValue, bool) {
	left, known := run.evaluate(expression.Left)
	if !known {
		return left, false
	}

	right, known := run.evaluate(expression.Right)
	if !known {
		return right, false
	}

	same := sameValue(left, right)
	if !same.isKnown {
		return unknownExecuted(), true
	}

	return booleanValue(same.isTrue == (expression.OperatorToken.Kind == shimast.KindEqualsEqualsEqualsToken)), true
}

// evaluateOperator is an operator of numbers and texts.
func (run *execution) evaluateOperator(expression *shimast.BinaryExpression) (executedValue, bool) {
	if operator, assigns := compoundOperators()[expression.OperatorToken.Kind]; assigns {
		return run.evaluateCompound(expression, operator)
	}

	kind := expression.OperatorToken.Kind

	operator := arithmeticOperators()[kind] + relationOperators()[kind]
	if operator == "" {
		return run.stop()
	}

	left, known := run.evaluatePrimitive(expression.Left)
	if !known {
		return left, false
	}

	right, known := run.evaluatePrimitive(expression.Right)
	if !known {
		return right, false
	}

	return operate(operator, left, right), true
}

// evaluateCompound is an assignment such as +=, which reads its place first.
func (run *execution) evaluateCompound(
	expression *shimast.BinaryExpression,
	operator string,
) (executedValue, bool) {
	place, known := run.placeOf(expression.Left)
	if !known {
		return unknownExecuted(), false
	}

	left := place.read()
	if !run.isOperand(expression.Left, left) {
		return run.stop()
	}

	right, known := run.evaluatePrimitive(expression.Right)
	if !known {
		return right, false
	}

	result := operate(operator, left, right)
	place.write(result)

	return result, true
}

// operate applies an operator to two operands that are no objects. A result that
// is not known is unknown.
func operate(operator string, left, right executedValue) executedValue {
	if operator == addition && (left.kind == textKind || right.kind == textKind) {
		return joined(left, right)
	}

	if left.kind != numberKind || right.kind != numberKind {
		return unknownExecuted()
	}

	return operateOnNumbers(operator, left.number, right.number)
}

// joined is the text of two operands, one behind the other.
func joined(left, right executedValue) executedValue {
	first, isFirst := left.asText()
	second, isSecond := right.asText()

	if !isFirst || !isSecond {
		return unknownExecuted()
	}

	return textValue(first + second)
}

// operateOnNumbers calculates as JavaScript does: both use the numbers of IEEE
// 754. The conversions keep the compiler from joining two operations into one.
func operateOnNumbers(operator string, left, right float64) executedValue {
	switch operator {
	case addition:
		return numberValue(float64(left + right))
	case settings.Subtraction:
		return numberValue(float64(left - right))
	case multiplication:
		return numberValue(float64(left * right))
	case division:
		return numberValue(float64(left / right))
	case remainder:
		return numberValue(math.Mod(left, right))
	default:
		return compareNumbers(operator, left, right)
	}
}

func compareNumbers(operator string, left, right float64) executedValue {
	switch operator {
	case settings.LessThan:
		return booleanValue(left < right)
	case settings.LessOrEqual:
		return booleanValue(left <= right)
	case settings.GreaterThan:
		return booleanValue(left > right)
	case settings.GreaterOrEqual:
		return booleanValue(left >= right)
	default:
		return unknownExecuted()
	}
}
