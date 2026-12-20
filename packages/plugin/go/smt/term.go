// Package smt encodes JavaScript values and contract conditions as SMT-LIB2
// terms and decides them with a pinned z3 binary over stdin.
//
// Numbers are IEEE 754 binary64, exactly like JavaScript: the sort is
// (_ FloatingPoint 11 53) and arithmetic rounds to nearest-even (RNE). Over
// the reals z3 would prove false facts such as (a + b) - b === a.
package smt

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ts-contracts/plugin/predicate"
)

// Sort is the SMT sort of a term.
type Sort int

const (
	Float Sort = iota
	String
	Boolean
)

// SMT returns the SMT-LIB2 spelling of the sort.
func (sort Sort) SMT() string {
	switch sort {
	case String:
		return "String"
	case Boolean:
		return "Bool"
	}

	return "(_ FloatingPoint 11 53)"
}

// Term is an SMT-LIB2 expression with its sort.
type Term struct {
	literal  *float64
	Text     string
	lengthOf string
	Sort     Sort
}

// Num encodes a float64 by its exact bit pattern, so the term denotes the very
// double JavaScript produces for the literal.
func Number(number float64) Term {
	switch {
	case math.IsNaN(number):
		return Term{Text: "(_ NaN 11 53)", Sort: Float}
	case math.IsInf(number, 1):
		return Term{Text: "(_ +oo 11 53)", Sort: Float}
	case math.IsInf(number, -1):
		return Term{Text: "(_ -oo 11 53)", Sort: Float}
	}

	bits := math.Float64bits(number)
	sign := bits >> 63
	exponent := (bits >> 52) & 0x7ff
	mantissa := bits & ((1 << 52) - 1)
	literal := number

	return Term{
		Text:    fmt.Sprintf("(fp #b%01b #b%011b #b%052b)", sign, exponent, mantissa),
		Sort:    Float,
		literal: &literal,
	}
}

// StrLit encodes a string literal. Characters outside printable ASCII use the
// \u{...} escape of SMT-LIB 2.6.
func StringLiteral(text string) Term {
	var builder strings.Builder
	builder.WriteByte('"')

	for _, right := range text {
		switch {
		case right == '"':
			builder.WriteString(`""`)
		case right >= 0x20 && right < 0x7f && right != '\\':
			builder.WriteRune(right)
		default:
			fmt.Fprintf(&builder, `\u{%x}`, right)
		}
	}

	builder.WriteByte('"')

	return Term{Text: builder.String(), Sort: String}
}

// BoolLit encodes true or false.
func BooleanLiteral(truth bool) Term {
	if truth {
		return Term{Text: "true", Sort: Boolean}
	}

	return Term{Text: "false", Sort: Boolean}
}

// Var references a declared constant.
func Variable(name string, sort Sort) Term { return Term{Text: name, Sort: sort} }

func apply(sort Sort, head string, arguments ...Term) Term {
	parts := make([]string, 0, len(arguments)+1)

	parts = append(parts, head)
	for _, left := range arguments {
		parts = append(parts, left.Text)
	}

	return Term{Text: "(" + strings.Join(parts, " ") + ")", Sort: sort}
}

// Arith applies a JavaScript arithmetic operator (+ - * /) to two doubles.
func Arithmetic(operator string, left, right Term) Term {
	head := map[string]string{"+": "fp.add RNE", "-": "fp.sub RNE", "*": "fp.mul RNE", "/": "fp.div RNE"}[operator]

	return apply(Float, head, left, right)
}

// Neg is JavaScript unary minus.
func Negate(left Term) Term { return apply(Float, "fp.neg", left) }

// Compare applies a JavaScript relational operator to two doubles. NaN
// compares false, and +0 === -0, exactly as in JavaScript.
func Compare(operator string, left, right Term) Term {
	if term, found := compareLength(operator, left, right); found {
		return term
	}

	switch operator {
	case "<":
		return apply(Boolean, "fp.lt", left, right)
	case "<=":
		return apply(Boolean, "fp.leq", left, right)
	case ">":
		return apply(Boolean, "fp.gt", left, right)
	case ">=":
		return apply(Boolean, "fp.geq", left, right)
	case "===":
		return apply(Boolean, "fp.eq", left, right)
	case "!==":
		return Not(apply(Boolean, "fp.eq", left, right))
	}

	panic("smt: unknown comparison " + operator)
}

// Eq is SMT equality, used for strings and booleans (JavaScript === on equal sorts).
func Equal(left, right Term) Term { return apply(Boolean, "=", left, right) }

// And, Or and Not are boolean connectives.
func And(ts ...Term) Term {
	if len(ts) == 0 {
		return BooleanLiteral(true)
	}

	if len(ts) == 1 {
		return ts[0]
	}

	return apply(Boolean, "and", ts...)
}

func Or(ts ...Term) Term {
	if len(ts) == 0 {
		return BooleanLiteral(false)
	}

	if len(ts) == 1 {
		return ts[0]
	}

	return apply(Boolean, "or", ts...)
}
func Not(left Term) Term { return apply(Boolean, "not", left) }

// Ite is the conditional operator.
func IfThenElse(term, left, right Term) Term { return apply(left.Sort, "ite", term, left, right) }

// Concat is string concatenation.
func Concat(left, right Term) Term { return apply(String, "str.++", left, right) }

// Length is the length of a string as a double. Note: SMT strings count
// Unicode code points, JavaScript counts UTF-16 code units; they agree on
// emptiness and on all strings without astral-plane characters.
func Length(term Term) Term {
	return Term{Text: "((_ to_fp 11 53) RNE (to_real (str.len " + term.Text + ")))", Sort: Float, lengthOf: term.Text}
}

// compareLength decides s.length <op> literal in integer arithmetic. The
// length is a non-negative integer below 2^53, so it converts to a double
// exactly and comparing it with an integer literal in Int is equivalent to
// the Float64 comparison. Mixing the string and floating-point theories
// otherwise makes z3 run out of resources on trivial goals.
func compareLength(operator string, left, right Term) (Term, bool) {
	flip := map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<=", "===": "===", "!==": "!=="}
	if left.lengthOf == "" && right.lengthOf != "" {
		left, right, operator = right, left, flip[operator]
	}

	if left.lengthOf == "" || right.literal == nil {
		return Term{}, false
	}

	number := *right.literal
	if math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) || math.Abs(number) > 1<<53 {
		return Term{}, false
	}

	integer := strconv.FormatInt(int64(math.Abs(number)), 10)
	if number < 0 {
		integer = "(- " + integer + ")"
	}

	length := "(str.len " + left.lengthOf + ")"

	switch operator {
	case "===":
		return Term{Text: "(= " + length + " " + integer + ")", Sort: Boolean}, true
	case "!==":
		return Term{Text: "(not (= " + length + " " + integer + "))", Sort: Boolean}, true
	}

	return Term{Text: "(" + operator + " " + length + " " + integer + ")", Sort: Boolean}, true
}

// IsFinite is Number.isFinite for a double.
func IsFinite(left Term) Term {
	return Not(Or(apply(Boolean, "fp.isInfinite", left), apply(Boolean, "fp.isNaN", left)))
}

// IsInteger is Number.isInteger for a double.
func IsInteger(left Term) Term {
	return And(IsFinite(left), apply(Boolean, "fp.eq", apply(Float, "fp.roundToIntegral RTZ", left), left))
}

// IsNaN is Number.isNaN for a double.
func IsNaN(left Term) Term { return apply(Boolean, "fp.isNaN", left) }

// MathCall encodes the JavaScript Math builtins the analyser supports, with
// their exact ECMAScript semantics for NaN, infinities and signed zeros.
func MathCall(name string, arguments []Term) (Term, bool) {
	switch name {
	case "abs":
		if len(arguments) == 1 {
			return apply(Float, "fp.abs", arguments[0]), true
		}
	case "floor", "ceil", "trunc":
		if len(arguments) == 1 {
			mode := map[string]string{"floor": "RTN", "ceil": "RTP", "trunc": "RTZ"}[name]

			return apply(Float, "fp.roundToIntegral "+mode, arguments[0]), true
		}
	case "round":
		if len(arguments) == 1 {
			value := arguments[0]
			term := apply(Float, "fp.roundToIntegral RTN", value)
			half := Number(0.5)
			roundedUp := IfThenElse(
				apply(Boolean, "fp.geq", Arithmetic("-", value, term), half),
				Arithmetic("+", term, Number(1)),
				term,
			)
			// Math.round returns -0 for x in [-0.5, -0].
			negativeZero := And(apply(Boolean, "fp.isNegative", value), apply(Boolean, "fp.geq", value, Number(-0.5)))

			return IfThenElse(negativeZero, Number(math.Copysign(0, -1)), roundedUp), true
		}
	case "min", "max":
		if len(arguments) == 2 {
			left, right := arguments[0], arguments[1]

			lessThan, greaterThan := "fp.lt", "fp.gt"
			if name == "max" {
				lessThan, greaterThan = greaterThan, lessThan
			}
			// On equal operands only the sign of zero can differ: min prefers
			// -0, max prefers +0.
			tie := IfThenElse(apply(Boolean, "fp.isNegative", left), left, right)
			if name == "max" {
				tie = IfThenElse(apply(Boolean, "fp.isNegative", left), right, left)
			}

			body := IfThenElse(
				apply(Boolean, lessThan, left, right),
				left,
				IfThenElse(apply(Boolean, greaterThan, left, right), right, tie),
			)

			return IfThenElse(Or(IsNaN(left), IsNaN(right)), Number(math.NaN()), body), true
		}
	}

	return Term{}, false
}

// ApplyPredicate instantiates a contract condition for the value x.
func ApplyPredicate(predicate *predicate.Predicate, value Term) Term {
	return encodePredicate(predicate.Root, value)
}

func encodePredicate(expression *predicate.Expression, value Term) Term {
	switch expression.Kind {
	case predicate.KindNumber:
		return Number(expression.Number)
	case predicate.KindBoolean:
		return BooleanLiteral(expression.Boolean)
	case predicate.KindBinder:
		return value
	}

	arguments := expression.Arguments
	switch expression.Operator {
	case predicate.OperatorOr:
		return Or(encodePredicate(arguments[0], value), encodePredicate(arguments[1], value))
	case predicate.OperatorAnd:
		return And(encodePredicate(arguments[0], value), encodePredicate(arguments[1], value))
	case predicate.OperatorNot:
		return Not(encodePredicate(arguments[0], value))
	case predicate.OperatorNegate:
		return Negate(encodePredicate(arguments[0], value))
	case predicate.OperatorLength:
		return Length(encodePredicate(arguments[0], value))
	case predicate.OperatorIsInteger:
		return IsInteger(encodePredicate(arguments[0], value))
	case predicate.OperatorIsFinite:
		return IsFinite(encodePredicate(arguments[0], value))
	case predicate.OperatorAdd, predicate.OperatorSubtract, predicate.OperatorMultiply, predicate.OperatorDivide:
		return Arithmetic(
			string(expression.Operator),
			encodePredicate(arguments[0], value),
			encodePredicate(arguments[1], value),
		)
	default:
		return Compare(
			string(expression.Operator),
			encodePredicate(arguments[0], value),
			encodePredicate(arguments[1], value),
		)
	}
}
