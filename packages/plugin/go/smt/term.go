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
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Sort is the SMT sort of a term.
type Sort int

// The sorts of terms.
const (
	Float Sort = iota
	String
	Boolean
)

// singleTerm is the number of terms a conjunction or a list with one term has.
const singleTerm = 1

// The SMT-LIB2 spelling of the floating-point predicates the encoding uses
// more than once.
const (
	floatEqual          = "fp.eq"
	floatGreaterThan    = "fp.gt"
	floatLessThan       = "fp.lt"
	floatLessOrEqual    = "fp.leq"
	floatGreaterOrEqual = "fp.geq"
	floatIsNegative     = "fp.isNegative"
)

// The SMT-LIB2 spelling of the operations that more than one file writes or reads.
const (
	listNot          = "not"
	listAnd          = "and"
	listOr           = "or"
	listChoice       = "ite"
	listSame         = "="
	floatAdd         = "fp.add"
	floatSubtract    = "fp.sub"
	floatMultiply    = "fp.mul"
	floatDivide      = "fp.div"
	floatNegate      = "fp.neg"
	floatMagnitude   = "fp.abs"
	floatSquareRoot  = "fp.sqrt"
	floatIsNaN       = "fp.isNaN"
	floatIsInfinite  = "fp.isInfinite"
	floatIsZero      = "fp.isZero"
	roundToIntegral  = "fp.roundToIntegral"
	roundToNearest   = "RNE"
	roundToZero      = "RTZ"
	roundDown        = "RTN"
	roundUp          = "RTP"
	convertedInteger = "(_ to_fp 11 53)"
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
)

// LargestSafeInteger is Number.MAX_SAFE_INTEGER, 2^53 - 1.
const LargestSafeInteger = exactIntegerBound - 1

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
	origin *origin
	// uses are the definitions the text names (named).
	uses *definitions
	Text string
	Sort Sort
}

// origin is what a number was made from, for the operations that have a
// cheaper encoding for it.
type origin struct {
	literal *float64
	// lengthOf is the text whose length the number is, or nil.
	lengthOf *Term
	// bits is the bit vector whose double the number is, the result of a bitwise
	// operator, or nil.
	bits *Term
	// remainder is the remainder that a condition describes, or nil.
	remainder *remainderOf
	// bigInteger marks a number that a counterexample shows as a bigint.
	bigInteger bool
}

// remainderOf are the two sides of the operator % and the constant that is its result.
type remainderOf struct{ dividend, divisor, result Term }

func term(text string, sort Sort) Term { return termWith(text, sort, nil) }

func termWith(text string, sort Sort, uses *definitions) Term {
	return Term{Text: text, Sort: sort, origin: nil, uses: uses}
}

// composed is a term whose text contains the texts of its operands.
func composed(text string, sort Sort, operands ...Term) Term {
	return namedParts(termWith(text, sort, usesOf(operands...)))
}

// Number encodes a float64 by its exact bit pattern, so the term denotes the
// very double JavaScript produces for the literal.
func Number(number float64) Term {
	switch {
	case math.IsNaN(number):
		return term("(_ NaN 11 53)", Float)
	case math.IsInf(number, settings.PositiveSign):
		return term("(_ +oo 11 53)", Float)
	case math.IsInf(number, settings.NegativeSign):
		return term("(_ -oo 11 53)", Float)
	default:
	}

	bits := math.Float64bits(number)
	sign := bits >> signShift
	exponent := (bits >> exponentShift) & exponentMask
	mantissa := bits & mantissaMask
	literal := number

	return Term{
		Text:   fmt.Sprintf("(fp #b%01b #b%011b #b%052b)", sign, exponent, mantissa),
		Sort:   Float,
		uses:   nil,
		origin: &origin{literal: &literal, lengthOf: nil, bits: nil, remainder: nil, bigInteger: false},
	}
}

// NumberLiteral returns the number a term made by Number denotes, or false
// for any other term.
func (term *Term) NumberLiteral() (float64, bool) {
	literal := term.madeFrom().literal
	if literal == nil {
		return settings.Zero, false
	}

	return *literal, true
}

// madeFrom is what the term was made from, empty when that is not known.
func (term *Term) madeFrom() origin {
	if term.origin == nil {
		return origin{literal: nil, lengthOf: nil, bits: nil, remainder: nil, bigInteger: false}
	}

	return *term.origin
}

// StringLiteral encodes a string literal as its UTF-16 code units, one
// character of z3 for each, so that length, equality and concatenation agree
// with JavaScript. Units outside printable ASCII use the \u{...} escape of
// SMT-LIB 2.6, also a lone surrogate, which TypeScript keeps in three bytes that
// are not valid UTF-8. They come only from an escape: the analysis rejects a
// source text that holds them as raw bytes. settings.StringEncodingOption makes
// a character of z3 one unit in a string constant too.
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

	parts := make([]string, settings.EmptyLength, headParts+len(arguments))

	parts = append(parts, head)
	for _, argument := range arguments {
		parts = append(parts, argument.Text)
	}

	text := settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis

	return named(termWith(text, sort, usesOf(arguments...)))
}

// Arithmetic applies a JavaScript arithmetic operator (+ - * /) to two doubles.
func Arithmetic(operator string, left, right Term) Term {
	head := map[string]string{"+": "fp.add RNE", "-": "fp.sub RNE", "*": "fp.mul RNE", "/": "fp.div RNE"}[operator]

	return apply(Float, head, left, right)
}

// Negate is JavaScript unary minus.
func Negate(operand Term) Term { return apply(Float, floatNegate, operand) }

// Compare applies a JavaScript relational operator to two doubles. NaN
// compares false, and +0 === -0, exactly as in JavaScript.
func Compare(operator string, left, right Term) Term {
	lengthComparison, found := compareLength(operator, left, right)
	if found {
		return lengthComparison
	}

	switch operator {
	case settings.LessThan:
		return apply(Boolean, floatLessThan, left, right)
	case settings.LessOrEqual:
		return apply(Boolean, floatLessOrEqual, left, right)
	case settings.GreaterThan:
		return apply(Boolean, floatGreaterThan, left, right)
	case settings.GreaterOrEqual:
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
func Equal(left, right Term) Term { return apply(Boolean, listSame, left, right) }

// And is the boolean conjunction of terms.
func And(terms ...Term) Term {
	if len(terms) == settings.EmptyLength {
		return BooleanLiteral(true)
	}

	if len(terms) == singleTerm {
		return terms[settings.FirstElement]
	}

	return apply(Boolean, listAnd, terms...)
}

// Or is the boolean disjunction of terms.
func Or(terms ...Term) Term {
	if len(terms) == settings.EmptyLength {
		return BooleanLiteral(false)
	}

	if len(terms) == singleTerm {
		return terms[settings.FirstElement]
	}

	return apply(Boolean, listOr, terms...)
}

// Not is the boolean negation.
func Not(operand Term) Term { return apply(Boolean, listNot, operand) }

// IfThenElse is the conditional operator. Two equal results need no condition.
func IfThenElse(condition, whenTrue, whenFalse Term) Term {
	if whenTrue.Text == whenFalse.Text {
		return whenTrue
	}

	return apply(whenTrue.Sort, listChoice, condition, whenTrue, whenFalse)
}

// Concatenate is string concatenation.
func Concatenate(left, right Term) Term { return apply(String, "str.++", left, right) }

// Length is the length of a string as a double. str.len counts the characters
// of z3, which are the UTF-16 code units JavaScript counts (StringLiteral).
func Length(operand Term) Term {
	length := composed("((_ to_fp 11 53) RNE (to_real (str.len "+operand.Text+")))", Float, operand)
	length.origin = &origin{literal: nil, lengthOf: &operand, bits: nil, remainder: nil, bigInteger: false}

	return length
}

// compareLength decides value.length <operator> literal in integer arithmetic.
// The length is a non-negative integer below 2^53, so it converts to a double
// exactly and comparing it with an integer literal in Int is equivalent to
// the Float64 comparison. Mixing the string and floating-point theories
// otherwise makes z3 run out of resources on trivial goals.
func compareLength(operator string, left, right Term) (Term, bool) {
	var none Term

	flipped := map[string]string{
		settings.LessThan:       settings.GreaterThan,
		settings.LessOrEqual:    settings.GreaterOrEqual,
		settings.GreaterThan:    settings.LessThan,
		settings.GreaterOrEqual: settings.LessOrEqual,
		strictEqual:             strictEqual,
		strictNotEqual:          strictNotEqual,
	}
	if left.madeFrom().lengthOf == nil && right.madeFrom().lengthOf != nil {
		left, right, operator = right, left, flipped[operator]
	}

	text := left.madeFrom().lengthOf

	number, isLiteral := right.NumberLiteral()
	if text == nil || !isLiteral {
		return none, false
	}

	integer, found := integerLiteral(number)
	if !found {
		return none, false
	}

	length := "(str.len " + text.Text + settings.CloseParenthesis

	switch operator {
	case strictEqual:
		return composed("(= "+length+settings.Space+integer+settings.CloseParenthesis, Boolean, *text), true
	case strictNotEqual:
		return composed("(not (= "+length+settings.Space+integer+"))", Boolean, *text), true
	default:
		return composed(
			settings.OpenParenthesis+operator+settings.Space+length+settings.Space+integer+settings.CloseParenthesis,
			Boolean, *text,
		), true
	}
}

// integerLiteral spells an integral double below 2^53 in magnitude as an SMT
// Int literal.
func integerLiteral(number float64) (string, bool) {
	if math.IsNaN(number) || math.IsInf(number, settings.EitherSign) || number != math.Trunc(number) ||
		math.Abs(number) > exactIntegerBound {
		return "", false
	}

	integer := strconv.FormatInt(int64(math.Abs(number)), settings.DecimalBase)
	if number < settings.Zero {
		integer = "(- " + integer + ")"
	}

	return integer, true
}

// IsFinite is Number.isFinite for a double.
func IsFinite(operand Term) Term {
	return Not(Or(isInfinite(operand), apply(Boolean, floatIsNaN, operand)))
}

// IsInteger is Number.isInteger for a double.
func IsInteger(operand Term) Term {
	return And(IsFinite(operand), apply(Boolean, floatEqual, apply(Float, "fp.roundToIntegral RTZ", operand), operand))
}

// IsNegative is true for a double whose sign is negative: -0, a negative
// number or -Infinity.
func IsNegative(operand Term) Term { return apply(Boolean, floatIsNegative, operand) }

// IsNaN is Number.isNaN for a double.
func IsNaN(operand Term) Term { return apply(Boolean, floatIsNaN, operand) }

// mathFunctions encodes each supported Math builtin for its own number of
// arguments.
func mathFunctions() map[string]func(arguments []Term) Term {
	rounding := func(mode string) func(arguments []Term) Term {
		return func(arguments []Term) Term {
			return apply(Float, "fp.roundToIntegral "+mode, arguments[settings.FirstArgument])
		}
	}

	return map[string]func(arguments []Term) Term{
		"abs":   func(arguments []Term) Term { return absolute(arguments[settings.FirstArgument]) },
		"floor": rounding("RTN"),
		"ceil":  rounding("RTP"),
		"trunc": rounding("RTZ"),
		// ECMAScript asks for the square root rounded once, as IEEE 754 does.
		"sqrt":  func(arguments []Term) Term { return apply(Float, "fp.sqrt RNE", arguments[settings.FirstArgument]) },
		"round": func(arguments []Term) Term { return mathRound(arguments[settings.FirstArgument]) },
		"min": func(arguments []Term) Term {
			return mathMinimum(arguments[settings.FirstArgument], arguments[settings.SecondArgument])
		},
		"max": func(arguments []Term) Term {
			return mathMaximum(arguments[settings.FirstArgument], arguments[settings.SecondArgument])
		},
	}
}

// mathArity is the number of arguments each supported Math builtin takes.
func mathArity() map[string]int {
	const unary, binary = 1, 2

	return map[string]int{
		"abs": unary, "floor": unary, "ceil": unary, "trunc": unary, "round": unary,
		"sqrt": unary, "min": binary, "max": binary,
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

	return IfThenElse(negativeZero, Number(math.Copysign(settings.Zero, settings.NegativeSign)), roundedUp)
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
