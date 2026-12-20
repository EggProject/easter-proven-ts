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

// The sorts of terms.
const (
	Float Sort = iota
	String
	Boolean
)

// The JavaScript strict equality operators.
const (
	strictEqual    = "==="
	strictNotEqual = "!=="
)

// The bit layout of an IEEE 754 binary64 value.
const (
	signShift     = 63
	exponentShift = 52
	exponentMask  = 0x7ff
	mantissaMask  = 1<<exponentShift - 1
)

// SMT returns the SMT-LIB2 spelling of the sort.
func (sort Sort) SMT() string {
	switch sort {
	case String:
		return "String"
	case Boolean:
		return "Bool"
	case Float:
		return "(_ FloatingPoint 11 53)"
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

func term(text string, sort Sort) Term {
	return Term{Text: text, Sort: sort, literal: nil, lengthOf: ""}
}

// Number encodes a float64 by its exact bit pattern, so the term denotes the
// very double JavaScript produces for the literal.
func Number(number float64) Term {
	switch {
	case math.IsNaN(number):
		return term("(_ NaN 11 53)", Float)
	case math.IsInf(number, 1):
		return term("(_ +oo 11 53)", Float)
	case math.IsInf(number, -1):
		return term("(_ -oo 11 53)", Float)
	}

	bits := math.Float64bits(number)
	sign := bits >> signShift
	exponent := (bits >> exponentShift) & exponentMask
	mantissa := bits & mantissaMask
	literal := number

	return Term{
		Text:     fmt.Sprintf("(fp #b%01b #b%011b #b%052b)", sign, exponent, mantissa),
		Sort:     Float,
		literal:  &literal,
		lengthOf: "",
	}
}

// StringLiteral encodes a string literal. Characters outside printable ASCII
// use the \u{...} escape of SMT-LIB 2.6.
func StringLiteral(text string) Term {
	var builder strings.Builder
	builder.WriteByte('"')

	for _, character := range text {
		switch {
		case character == '"':
			builder.WriteString(`""`)
		case character >= 0x20 && character < 0x7f && character != '\\':
			builder.WriteRune(character)
		default:
			fmt.Fprintf(&builder, `\u{%x}`, character)
		}
	}

	builder.WriteByte('"')

	return term(builder.String(), String)
}

// BooleanLiteral encodes true or false.
func BooleanLiteral(truth bool) Term {
	if truth {
		return term("true", Boolean)
	}

	return term("false", Boolean)
}

// Variable references a declared constant.
func Variable(name string, sort Sort) Term { return term(name, sort) }

func apply(sort Sort, head string, arguments ...Term) Term {
	parts := make([]string, 0, len(arguments)+1)

	parts = append(parts, head)
	for _, argument := range arguments {
		parts = append(parts, argument.Text)
	}

	return term("("+strings.Join(parts, " ")+")", sort)
}

// Arithmetic applies a JavaScript arithmetic operator (+ - * /) to two doubles.
func Arithmetic(operator string, left, right Term) Term {
	head := map[string]string{"+": "fp.add RNE", "-": "fp.sub RNE", "*": "fp.mul RNE", "/": "fp.div RNE"}[operator]

	return apply(Float, head, left, right)
}

// Negate is JavaScript unary minus.
func Negate(operand Term) Term { return apply(Float, "fp.neg", operand) }

// Compare applies a JavaScript relational operator to two doubles. NaN
// compares false, and +0 === -0, exactly as in JavaScript.
func Compare(operator string, left, right Term) Term {
	lengthComparison, found := compareLength(operator, left, right)
	if found {
		return lengthComparison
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
	case strictEqual:
		return apply(Boolean, "fp.eq", left, right)
	case strictNotEqual:
		return Not(apply(Boolean, "fp.eq", left, right))
	}

	panic("smt: unknown comparison " + operator)
}

// Equal is SMT equality, used for strings and booleans (JavaScript === on equal sorts).
func Equal(left, right Term) Term { return apply(Boolean, "=", left, right) }

// And is the boolean conjunction of terms.
func And(terms ...Term) Term {
	if len(terms) == 0 {
		return BooleanLiteral(true)
	}

	if len(terms) == 1 {
		return terms[0]
	}

	return apply(Boolean, "and", terms...)
}

// Or is the boolean disjunction of terms.
func Or(terms ...Term) Term {
	if len(terms) == 0 {
		return BooleanLiteral(false)
	}

	if len(terms) == 1 {
		return terms[0]
	}

	return apply(Boolean, "or", terms...)
}

// Not is the boolean negation.
func Not(operand Term) Term { return apply(Boolean, "not", operand) }

// IfThenElse is the conditional operator.
func IfThenElse(condition, whenTrue, whenFalse Term) Term {
	return apply(whenTrue.Sort, "ite", condition, whenTrue, whenFalse)
}

// Concat is string concatenation.
func Concat(left, right Term) Term { return apply(String, "str.++", left, right) }

// Length is the length of a string as a double. Note: SMT strings count
// Unicode code points, JavaScript counts UTF-16 code units; they agree on
// emptiness and on all strings without astral-plane characters.
func Length(operand Term) Term {
	return Term{
		Text:     "((_ to_fp 11 53) RNE (to_real (str.len " + operand.Text + ")))",
		Sort:     Float,
		literal:  nil,
		lengthOf: operand.Text,
	}
}

// compareLength decides s.length <operator> literal in integer arithmetic.
// The length is a non-negative integer below 2^53, so it converts to a double
// exactly and comparing it with an integer literal in Int is equivalent to
// the Float64 comparison. Mixing the string and floating-point theories
// otherwise makes z3 run out of resources on trivial goals.
func compareLength(operator string, left, right Term) (Term, bool) {
	var none Term

	flipped := map[string]string{
		"<": ">", "<=": ">=", ">": "<", ">=": "<=", strictEqual: strictEqual, strictNotEqual: strictNotEqual,
	}
	if left.lengthOf == "" && right.lengthOf != "" {
		left, right, operator = right, left, flipped[operator]
	}

	if left.lengthOf == "" || right.literal == nil {
		return none, false
	}

	integer, found := integerLiteral(*right.literal)
	if !found {
		return none, false
	}

	length := "(str.len " + left.lengthOf + ")"

	switch operator {
	case strictEqual:
		return term("(= "+length+" "+integer+")", Boolean), true
	case strictNotEqual:
		return term("(not (= "+length+" "+integer+"))", Boolean), true
	}

	return term("("+operator+" "+length+" "+integer+")", Boolean), true
}

// integerLiteral spells an integral double below 2^53 in magnitude as an SMT
// Int literal.
func integerLiteral(number float64) (string, bool) {
	if math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) || math.Abs(number) > 1<<53 {
		return "", false
	}

	integer := strconv.FormatInt(int64(math.Abs(number)), 10)
	if number < 0 {
		integer = "(- " + integer + ")"
	}

	return integer, true
}

// IsFinite is Number.isFinite for a double.
func IsFinite(operand Term) Term {
	return Not(Or(apply(Boolean, "fp.isInfinite", operand), apply(Boolean, "fp.isNaN", operand)))
}

// IsInteger is Number.isInteger for a double.
func IsInteger(operand Term) Term {
	return And(IsFinite(operand), apply(Boolean, "fp.eq", apply(Float, "fp.roundToIntegral RTZ", operand), operand))
}

// IsNaN is Number.isNaN for a double.
func IsNaN(operand Term) Term { return apply(Boolean, "fp.isNaN", operand) }

// mathFunctions encodes each supported Math builtin for its own number of
// arguments.
func mathFunctions() map[string]func(arguments []Term) Term {
	rounding := func(mode string) func(arguments []Term) Term {
		return func(arguments []Term) Term { return apply(Float, "fp.roundToIntegral "+mode, arguments[0]) }
	}

	return map[string]func(arguments []Term) Term{
		"abs":   func(arguments []Term) Term { return apply(Float, "fp.abs", arguments[0]) },
		"floor": rounding("RTN"),
		"ceil":  rounding("RTP"),
		"trunc": rounding("RTZ"),
		"round": func(arguments []Term) Term { return mathRound(arguments[0]) },
		"min":   func(arguments []Term) Term { return mathMinimum(arguments[0], arguments[1]) },
		"max":   func(arguments []Term) Term { return mathMaximum(arguments[0], arguments[1]) },
	}
}

// mathArity is the number of arguments each supported Math builtin takes.
func mathArity() map[string]int {
	const unary, binary = 1, 2

	return map[string]int{
		"abs": unary, "floor": unary, "ceil": unary, "trunc": unary, "round": unary, "min": binary, "max": binary,
	}
}

// MathCall encodes the JavaScript Math builtins the analyser supports, with
// their exact ECMAScript semantics for NaN, infinities and signed zeros.
func MathCall(name string, arguments []Term) (Term, bool) {
	arity, found := mathArity()[name]
	if !found || len(arguments) != arity {
		var none Term

		return none, false
	}

	return mathFunctions()[name](arguments), true
}

func mathRound(value Term) Term {
	const half = 0.5

	rounded := apply(Float, "fp.roundToIntegral RTN", value)
	roundedUp := IfThenElse(
		apply(Boolean, "fp.geq", Arithmetic("-", value, rounded), Number(half)),
		Arithmetic("+", rounded, Number(1)),
		rounded,
	)
	// Math.round returns -0 for every value in [-0.5, -0].
	negativeZero := And(apply(Boolean, "fp.isNegative", value), apply(Boolean, "fp.geq", value, Number(-half)))

	return IfThenElse(negativeZero, Number(math.Copysign(0, -1)), roundedUp)
}

// mathMinimum is Math.min: on equal operands only the sign of zero can
// differ, and min prefers -0.
func mathMinimum(left, right Term) Term {
	tie := IfThenElse(apply(Boolean, "fp.isNegative", left), left, right)

	return mathSelect(left, right, "fp.lt", "fp.gt", tie)
}

// mathMaximum is Math.max: on equal operands max prefers +0.
func mathMaximum(left, right Term) Term {
	tie := IfThenElse(apply(Boolean, "fp.isNegative", left), right, left)

	return mathSelect(left, right, "fp.gt", "fp.lt", tie)
}

func mathSelect(left, right Term, preferLeft, preferRight string, tie Term) Term {
	body := IfThenElse(
		apply(Boolean, preferLeft, left, right),
		left,
		IfThenElse(apply(Boolean, preferRight, left, right), right, tie),
	)

	return IfThenElse(Or(IsNaN(left), IsNaN(right)), Number(math.NaN()), body)
}

// ApplyPredicate instantiates a contract condition for the value.
func ApplyPredicate(condition *predicate.Predicate, value Term) Term {
	return encodePredicate(condition.Root, value)
}

func encodePredicate(expression *predicate.Expression, value Term) Term {
	switch expression.Kind {
	case predicate.KindNumber:
		return Number(expression.Number)
	case predicate.KindBoolean:
		return BooleanLiteral(expression.Boolean)
	case predicate.KindBinder:
		return value
	case predicate.KindApply:
		return encodeApply(expression, value)
	}

	return value
}

// unaryEncodings encodes the predicate operators with one operand.
func unaryEncodings() map[predicate.Operator]func(operand Term) Term {
	return map[predicate.Operator]func(operand Term) Term{
		predicate.OperatorNot:       Not,
		predicate.OperatorNegate:    Negate,
		predicate.OperatorLength:    Length,
		predicate.OperatorIsInteger: IsInteger,
		predicate.OperatorIsFinite:  IsFinite,
	}
}

// binaryEncodings encodes the predicate operators with two operands; every
// other operator is a comparison.
func binaryEncodings() map[predicate.Operator]func(left, right Term) Term {
	arithmetic := func(operator predicate.Operator) func(left, right Term) Term {
		return func(left, right Term) Term { return Arithmetic(string(operator), left, right) }
	}

	return map[predicate.Operator]func(left, right Term) Term{
		predicate.OperatorOr:       func(left, right Term) Term { return Or(left, right) },
		predicate.OperatorAnd:      func(left, right Term) Term { return And(left, right) },
		predicate.OperatorAdd:      arithmetic(predicate.OperatorAdd),
		predicate.OperatorSubtract: arithmetic(predicate.OperatorSubtract),
		predicate.OperatorMultiply: arithmetic(predicate.OperatorMultiply),
		predicate.OperatorDivide:   arithmetic(predicate.OperatorDivide),
	}
}

func encodeApply(expression *predicate.Expression, value Term) Term {
	arguments := expression.Arguments
	if unary, found := unaryEncodings()[expression.Operator]; found {
		return unary(encodePredicate(arguments[0], value))
	}

	left, right := encodePredicate(arguments[0], value), encodePredicate(arguments[1], value)
	if binary, found := binaryEncodings()[expression.Operator]; found {
		return binary(left, right)
	}

	return Compare(string(expression.Operator), left, right)
}
