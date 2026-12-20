package predicate

import (
	"math"
	"strconv"
	"strings"
)

// FormatNumber renders a float64 the way JavaScript's Number.prototype.toString
// does for the values the plugin prints (finite decimal, exponent form outside
// [1e-7, 1e21), Infinity, NaN, and -0 kept visible as "-0").
func FormatNumber(number float64) string {
	switch {
	case math.IsNaN(number):
		return "NaN"
	case math.IsInf(number, 1):
		return "Infinity"
	case math.IsInf(number, -1):
		return "-Infinity"
	case number == 0 && math.Signbit(number):
		return "-0"
	}

	absolute := math.Abs(number)
	if absolute >= 1e21 || (absolute < 1e-7 && absolute != 0) {
		text := strconv.FormatFloat(number, 'e', -1, 64)
		// Go prints e+06 / e-07; JavaScript prints e+6 / e-7.
		mantissa, exponent, _ := strings.Cut(text, "e")
		sign := exponent[0]

		digits := strings.TrimLeft(exponent[1:], "0")
		if digits == "" {
			digits = "0"
		}

		return mantissa + "e" + string(sign) + digits
	}

	return strconv.FormatFloat(number, 'f', -1, 64)
}

// Format renders the predicate from its syntax tree in a canonical, fully
// parenthesized form. It is used for messages; it never reproduces the
// original source text.
func (predicate *Predicate) Format() string { return format(predicate.Root, predicate.Base.Binder()) }

func booleanText(truth bool) string {
	if truth {
		return trueKeyword
	}

	return falseKeyword
}

func format(expression *Expression, binder string) string {
	switch expression.Kind {
	case KindNumber:
		return FormatNumber(expression.Number)
	case KindBoolean:
		return booleanText(expression.Boolean)
	case KindBinder:
		return binder
	case KindApply:
		return formatApply(expression, binder)
	}

	return binder
}

func formatApply(expression *Expression, binder string) string {
	arguments := expression.Arguments
	switch expression.Operator {
	case OperatorNot:
		return "!" + format(arguments[0], binder)
	case OperatorNegate:
		return "-" + format(arguments[0], binder)
	case OperatorIsInteger, OperatorIsFinite:
		return string(expression.Operator) + "(" + format(arguments[0], binder) + ")"
	case OperatorLength:
		return format(arguments[0], binder) + ".length"
	default:
		return formatBinary(expression, binder)
	}
}

// isConnective reports whether expression is an application of || or &&.
func isConnective(expression *Expression) bool {
	return expression.Kind == KindApply &&
		(expression.Operator == OperatorOr || expression.Operator == OperatorAnd)
}

func formatBinary(expression *Expression, binder string) string {
	arguments := expression.Arguments
	left, right := format(arguments[0], binder), format(arguments[1], binder)

	leftOperator := arguments[0].Operator
	if isConnective(arguments[0]) &&
		(leftOperator == OperatorOr || expression.Operator == OperatorOr) &&
		expression.Operator != leftOperator {
		left = "(" + left + ")"
	}

	if isConnective(arguments[1]) && expression.Operator != arguments[1].Operator {
		right = "(" + right + ")"
	}

	return left + " " + string(expression.Operator) + " " + right
}

// JavaScript generates a JavaScript boolean expression that evaluates the
// predicate for the value held in the identifier text. The output uses only
// operators and the `length` of a string primitive: no global object
// (Number, Math, ...) is referenced, so user code that patches globals or
// prototypes cannot change what a runtime check accepts. A typeof guard is
// always included.
func (predicate *Predicate) JavaScript(text string) string {
	guard := "typeof " + text + ` === "number"`
	if predicate.Base == BaseString {
		guard = "typeof " + text + ` === "string"`
	}

	return "(" + guard + " && " + javaScriptOf(predicate.Root, text) + ")"
}

func javaScriptOf(expression *Expression, text string) string {
	switch expression.Kind {
	case KindNumber:
		return "(" + FormatNumber(expression.Number) + ")"
	case KindBoolean:
		return booleanText(expression.Boolean)
	case KindBinder:
		return text
	case KindApply:
		return javaScriptOfApply(expression, text)
	}

	return text
}

func javaScriptOfApply(expression *Expression, text string) string {
	arguments := expression.Arguments
	switch expression.Operator {
	case OperatorNot:
		return "(!" + javaScriptOf(arguments[0], text) + ")"
	case OperatorNegate:
		return "(-" + javaScriptOf(arguments[0], text) + ")"
	case OperatorLength:
		return "(" + javaScriptOf(arguments[0], text) + ".length)"
	case OperatorIsFinite:
		value := javaScriptOf(arguments[0], text)

		return "(" + value + " - " + value + " === 0)"
	case OperatorIsInteger:
		value := javaScriptOf(arguments[0], text)

		return "(" + value + " - " + value + " === 0 && " + value + " % 1 === 0)"
	default:
		left, right := javaScriptOf(arguments[0], text), javaScriptOf(arguments[1], text)

		return "(" + left + " " + string(expression.Operator) + " " + right + ")"
	}
}
