package predicate

import (
	"math"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The numbers that rendering a number the way JavaScript does needs.
const (
	// exponentFormFrom is the smallest magnitude JavaScript prints in exponent
	// form, and exponentFormBelow the magnitude below which it prints every
	// number other than zero in exponent form.
	exponentFormFrom  = 1e21
	exponentFormBelow = 1e-7
	// shortestDigits asks strconv for the fewest digits that read back as the
	// same number.
	shortestDigits = -1
	// The sign of an exponent stands before its digits.
	exponentSignPosition = 0
	exponentDigitsStart  = 1
)

// FormatNumber renders a float64 the way JavaScript's Number.prototype.toString
// does for the values the plugin prints (finite decimal, exponent form outside
// [1e-7, 1e21), Infinity, NaN, and -0 kept visible as "-0").
func FormatNumber(number float64) string {
	if text, special := specialNumberText(number); special {
		return text
	}

	absolute := math.Abs(number)
	if absolute >= exponentFormFrom || (absolute < exponentFormBelow && absolute != settings.Zero) {
		return exponentForm(number)
	}

	return strconv.FormatFloat(number, 'f', shortestDigits, settings.DoubleBits)
}

// specialNumberText renders NaN and the infinities the way JavaScript does,
// and -0 visibly as "-0".
func specialNumberText(number float64) (string, bool) {
	switch {
	case math.IsNaN(number):
		return "NaN", true
	case math.IsInf(number, settings.PositiveSign):
		return "Infinity", true
	case math.IsInf(number, settings.NegativeSign):
		return "-Infinity", true
	case number == settings.Zero && math.Signbit(number):
		return "-0", true
	default:
		return "", false
	}
}

// exponentForm renders a number in the exponent form of JavaScript. Go
// prints e+06 / e-07; JavaScript prints e+6 / e-7.
func exponentForm(number float64) string {
	text := strconv.FormatFloat(number, 'e', shortestDigits, settings.DoubleBits)
	mantissa, exponent, _ := strings.Cut(text, "e")
	sign := exponent[exponentSignPosition]

	digits := strings.TrimLeft(exponent[exponentDigitsStart:], "0")
	if digits == "" {
		digits = "0"
	}

	return mantissa + "e" + string(sign) + digits
}

// Format renders the predicate from its syntax tree in a canonical, fully
// parenthesized form. It is used for messages; it never reproduces the
// original source text.
func (predicate *Predicate) Format() string { return format(predicate.Root) }

// Conjuncts splits a condition at its top-level && into the conditions it
// requires, in order: Number.isFinite(value) && value >= 0 gives both sides.
// A condition without a top-level && is its only conjunct.
func (predicate *Predicate) Conjuncts() []*Predicate {
	var conjuncts []*Predicate

	var split func(expression *Expression)

	split = func(expression *Expression) {
		if expression.Kind == KindApply && expression.Operator == OperatorAnd {
			split(expression.Left())
			split(expression.Right())

			return
		}

		conjuncts = append(conjuncts, &Predicate{Root: expression, Source: format(expression), Base: predicate.Base})
	}
	split(predicate.Root)

	return conjuncts
}

func format(expression *Expression) string {
	switch expression.Kind {
	case KindNumber:
		return FormatNumber(expression.Number)
	case KindBoolean:
		return strconv.FormatBool(expression.Boolean)
	case KindBinder:
		return Binder
	case KindApply:
		return formatApply(expression)
	}

	return Binder
}

func formatApply(expression *Expression) string {
	switch expression.Operator {
	case OperatorNot:
		return string(OperatorNot) + format(expression.Operand())
	case OperatorNegate:
		return string(OperatorSubtract) + format(expression.Operand())
	case OperatorIsInteger, OperatorIsFinite:
		return string(expression.Operator) + parenthesized(format(expression.Operand()))
	case OperatorLength:
		return format(expression.Operand()) + ".length"
	default:
		return formatBinary(expression)
	}
}

// parenthesized puts text in parentheses.
func parenthesized(text string) string {
	return settings.OpenParenthesis + text + settings.CloseParenthesis
}

// isConnective reports whether expression is an application of || or &&.
func isConnective(expression *Expression) bool {
	return expression.Kind == KindApply &&
		(expression.Operator == OperatorOr || expression.Operator == OperatorAnd)
}

func formatBinary(expression *Expression) string {
	leftArgument, rightArgument := expression.Left(), expression.Right()
	left, right := format(leftArgument), format(rightArgument)

	leftOperator := leftArgument.Operator
	if isConnective(leftArgument) &&
		(leftOperator == OperatorOr || expression.Operator == OperatorOr) &&
		expression.Operator != leftOperator {
		left = parenthesized(left)
	}

	if isConnective(rightArgument) && expression.Operator != rightArgument.Operator {
		right = parenthesized(right)
	}

	return left + settings.Space + string(expression.Operator) + settings.Space + right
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

	return parenthesized(guard + " && " + javaScriptOf(predicate.Root, text))
}

func javaScriptOf(expression *Expression, text string) string {
	switch expression.Kind {
	case KindNumber:
		return parenthesized(FormatNumber(expression.Number))
	case KindBoolean:
		return strconv.FormatBool(expression.Boolean)
	case KindBinder:
		return text
	case KindApply:
		return javaScriptOfApply(expression, text)
	}

	return text
}

func javaScriptOfApply(expression *Expression, text string) string {
	switch expression.Operator {
	case OperatorNot:
		return parenthesized(string(OperatorNot) + javaScriptOf(expression.Operand(), text))
	case OperatorNegate:
		return parenthesized(string(OperatorSubtract) + javaScriptOf(expression.Operand(), text))
	case OperatorLength:
		return parenthesized(javaScriptOf(expression.Operand(), text) + ".length")
	case OperatorIsFinite:
		value := javaScriptOf(expression.Operand(), text)

		return parenthesized(value + " - " + value + " === 0")
	case OperatorIsInteger:
		value := javaScriptOf(expression.Operand(), text)

		return parenthesized(value + " - " + value + " === 0 && " + value + " % 1 === 0")
	default:
		left, right := javaScriptOf(expression.Left(), text), javaScriptOf(expression.Right(), text)

		return parenthesized(left + settings.Space + string(expression.Operator) + settings.Space + right)
	}
}
