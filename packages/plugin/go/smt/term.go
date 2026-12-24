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

	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
)

// Sort is the SMT sort of a term.
type Sort int

// The sorts of terms.
const (
	Float Sort = iota
	String
	Boolean
)

// The lengths, positions and signs the encoding compares with and indexes by.
const (
	emptyLength    = 0
	startOfText    = 0
	singleTerm     = 1
	firstElement   = 0
	firstArgument  = 0
	secondArgument = 1
	// positiveSign and negativeSign select an infinity in math.IsInf and
	// math.Inf, or the sign of math.Copysign; eitherSign accepts both
	// infinities in math.IsInf.
	positiveSign = 1
	negativeSign = -1
	eitherSign   = 0
	zero         = 0
)

// The SMT-LIB2 spelling of a list and of the floating-point predicates the
// encoding uses more than once.
const (
	openParenthesis     = "("
	closeParenthesis    = ")"
	space               = " "
	floatEqual          = "fp.eq"
	floatGreaterThan    = "fp.gt"
	floatLessThan       = "fp.lt"
	floatGreaterOrEqual = "fp.geq"
	floatIsNegative     = "fp.isNegative"
	greaterThan         = ">"
	greaterOrEqual      = ">="
	lessThan            = "<"
	lessOrEqual         = "<="
)

// The numbers that spelling a number as an SMT-LIB2 term needs.
const (
	// printableStart and printableEnd bound the printable ASCII characters,
	// which a string literal spells as themselves.
	printableStart = 0x20
	printableEnd   = 0x7f
	// largestUnit is the largest UTF-16 code unit. JavaScript holds a character
	// above it as two units, a surrogate pair.
	largestUnit = 0xffff
	// exactIntegerBound is 2^53: every integer up to it in magnitude is a
	// double.
	exactIntegerBound = 1 << 53
	decimal           = 10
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
	case math.IsInf(number, positiveSign):
		return term("(_ +oo 11 53)", Float)
	case math.IsInf(number, negativeSign):
		return term("(_ -oo 11 53)", Float)
	default:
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

// NumberLiteral returns the number a term made by Number denotes, or false
// for any other term.
func (term *Term) NumberLiteral() (float64, bool) {
	if term.literal == nil {
		return zero, false
	}

	return *term.literal, true
}

// StringLiteral encodes a string literal as its UTF-16 code units, one
// character of z3 for each, so that length, equality and concatenation agree
// with JavaScript. Units outside printable ASCII use the \u{...} escape of
// SMT-LIB 2.6, also a lone surrogate, which TypeScript keeps in three bytes that
// are not valid UTF-8. They come only from an escape: the analysis rejects a
// source text that holds them as raw bytes.
//
// A string constant of z3 can also hold characters up to U+2FFFF, which are no
// units. So z3 decides about more texts than JavaScript has, and what holds for
// all of them holds for those of JavaScript.
func StringLiteral(text string) Term {
	var builder strings.Builder
	builder.WriteByte('"')

	for rest := text; rest != ""; {
		character, size := shimstringutil.DecodeJSStringRune(rest)
		rest = rest[size:]

		switch {
		case character == '"':
			builder.WriteString(`""`)
		case character >= printableStart && character < printableEnd && character != '\\':
			builder.WriteRune(character)
		case character > largestUnit:
			high, low := shimstringutil.CodePointToSurrogatePair(character)
			fmt.Fprintf(&builder, `\u{%x}\u{%x}`, high, low)
		default:
			fmt.Fprintf(&builder, `\u{%x}`, character)
		}
	}

	builder.WriteByte('"')

	return term(builder.String(), String)
}

// BooleanLiteral encodes true or false.
func BooleanLiteral(truth bool) Term { return term(strconv.FormatBool(truth), Boolean) }

// Variable references a declared constant.
func Variable(name string, sort Sort) Term { return term(name, sort) }

func apply(sort Sort, head string, arguments ...Term) Term {
	// The head comes before the arguments.
	const headParts = 1

	parts := make([]string, emptyLength, headParts+len(arguments))

	parts = append(parts, head)
	for _, argument := range arguments {
		parts = append(parts, argument.Text)
	}

	return term(openParenthesis+strings.Join(parts, space)+closeParenthesis, sort)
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
	case lessThan:
		return apply(Boolean, floatLessThan, left, right)
	case lessOrEqual:
		return apply(Boolean, "fp.leq", left, right)
	case greaterThan:
		return apply(Boolean, floatGreaterThan, left, right)
	case greaterOrEqual:
		return apply(Boolean, floatGreaterOrEqual, left, right)
	case strictEqual:
		return apply(Boolean, floatEqual, left, right)
	case strictNotEqual:
		return Not(apply(Boolean, floatEqual, left, right))
	default:
	}

	panic("smt: unknown comparison " + operator)
}

// Equal is SMT equality, used for strings and booleans (JavaScript === on equal sorts).
func Equal(left, right Term) Term { return apply(Boolean, "=", left, right) }

// And is the boolean conjunction of terms.
func And(terms ...Term) Term {
	if len(terms) == emptyLength {
		return BooleanLiteral(true)
	}

	if len(terms) == singleTerm {
		return terms[firstElement]
	}

	return apply(Boolean, "and", terms...)
}

// Or is the boolean disjunction of terms.
func Or(terms ...Term) Term {
	if len(terms) == emptyLength {
		return BooleanLiteral(false)
	}

	if len(terms) == singleTerm {
		return terms[firstElement]
	}

	return apply(Boolean, "or", terms...)
}

// Not is the boolean negation.
func Not(operand Term) Term { return apply(Boolean, "not", operand) }

// IfThenElse is the conditional operator.
func IfThenElse(condition, whenTrue, whenFalse Term) Term {
	return apply(whenTrue.Sort, "ite", condition, whenTrue, whenFalse)
}

// Concatenate is string concatenation.
func Concatenate(left, right Term) Term { return apply(String, "str.++", left, right) }

// Length is the length of a string as a double. str.len counts the characters
// of z3, which are the UTF-16 code units JavaScript counts (StringLiteral).
func Length(operand Term) Term {
	return Term{
		Text:     "((_ to_fp 11 53) RNE (to_real (str.len " + operand.Text + ")))",
		Sort:     Float,
		literal:  nil,
		lengthOf: operand.Text,
	}
}

// compareLength decides value.length <operator> literal in integer arithmetic.
// The length is a non-negative integer below 2^53, so it converts to a double
// exactly and comparing it with an integer literal in Int is equivalent to
// the Float64 comparison. Mixing the string and floating-point theories
// otherwise makes z3 run out of resources on trivial goals.
func compareLength(operator string, left, right Term) (Term, bool) {
	var none Term

	flipped := map[string]string{
		lessThan:       greaterThan,
		lessOrEqual:    greaterOrEqual,
		greaterThan:    lessThan,
		greaterOrEqual: lessOrEqual,
		strictEqual:    strictEqual,
		strictNotEqual: strictNotEqual,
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

	length := "(str.len " + left.lengthOf + closeParenthesis

	switch operator {
	case strictEqual:
		return term("(= "+length+space+integer+closeParenthesis, Boolean), true
	case strictNotEqual:
		return term("(not (= "+length+space+integer+"))", Boolean), true
	default:
		return term(openParenthesis+operator+space+length+space+integer+closeParenthesis, Boolean), true
	}
}

// integerLiteral spells an integral double below 2^53 in magnitude as an SMT
// Int literal.
func integerLiteral(number float64) (string, bool) {
	if math.IsNaN(number) || math.IsInf(number, eitherSign) || number != math.Trunc(number) ||
		math.Abs(number) > exactIntegerBound {
		return "", false
	}

	integer := strconv.FormatInt(int64(math.Abs(number)), decimal)
	if number < zero {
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
	return And(IsFinite(operand), apply(Boolean, floatEqual, apply(Float, "fp.roundToIntegral RTZ", operand), operand))
}

// IsNegative is true for a double whose sign is negative: -0, a negative
// number or -Infinity.
func IsNegative(operand Term) Term { return apply(Boolean, floatIsNegative, operand) }

// IsNaN is Number.isNaN for a double.
func IsNaN(operand Term) Term { return apply(Boolean, "fp.isNaN", operand) }

// mathFunctions encodes each supported Math builtin for its own number of
// arguments.
func mathFunctions() map[string]func(arguments []Term) Term {
	rounding := func(mode string) func(arguments []Term) Term {
		return func(arguments []Term) Term {
			return apply(Float, "fp.roundToIntegral "+mode, arguments[firstArgument])
		}
	}

	return map[string]func(arguments []Term) Term{
		"abs":   func(arguments []Term) Term { return apply(Float, "fp.abs", arguments[firstArgument]) },
		"floor": rounding("RTN"),
		"ceil":  rounding("RTP"),
		"trunc": rounding("RTZ"),
		"round": func(arguments []Term) Term { return mathRound(arguments[firstArgument]) },
		"min": func(arguments []Term) Term {
			return mathMinimum(arguments[firstArgument], arguments[secondArgument])
		},
		"max": func(arguments []Term) Term {
			return mathMaximum(arguments[firstArgument], arguments[secondArgument])
		},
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
	// Math.round rounds down, then up by a whole when the rest is at least a half.
	const half, whole = 0.5, 1

	rounded := apply(Float, "fp.roundToIntegral RTN", value)
	roundedUp := IfThenElse(
		apply(Boolean, floatGreaterOrEqual, Arithmetic("-", value, rounded), Number(half)),
		Arithmetic("+", rounded, Number(whole)),
		rounded,
	)
	// Math.round returns -0 for every value in [-0.5, -0].
	negativeZero := And(
		apply(Boolean, floatIsNegative, value),
		apply(Boolean, floatGreaterOrEqual, value, Number(-half)),
	)

	return IfThenElse(negativeZero, Number(math.Copysign(zero, negativeSign)), roundedUp)
}

// mathMinimum is Math.min: on equal operands only the sign of zero can
// differ, and min prefers -0.
func mathMinimum(left, right Term) Term {
	tie := IfThenElse(apply(Boolean, floatIsNegative, left), left, right)

	return mathSelect(left, right, floatLessThan, floatGreaterThan, tie)
}

// mathMaximum is Math.max: on equal operands max prefers +0.
func mathMaximum(left, right Term) Term {
	tie := IfThenElse(apply(Boolean, floatIsNegative, left), right, left)

	return mathSelect(left, right, floatGreaterThan, floatLessThan, tie)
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
	if unary, found := unaryEncodings()[expression.Operator]; found {
		return unary(encodePredicate(expression.Operand(), value))
	}

	left, right := encodePredicate(expression.Left(), value), encodePredicate(expression.Right(), value)
	if binary, found := binaryEncodings()[expression.Operator]; found {
		return binary(left, right)
	}

	return Compare(string(expression.Operator), left, right)
}
