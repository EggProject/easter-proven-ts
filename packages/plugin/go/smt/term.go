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
	Str
	Bool
)

// SMT returns the SMT-LIB2 spelling of the sort.
func (s Sort) SMT() string {
	switch s {
	case Str:
		return "String"
	case Bool:
		return "Bool"
	}
	return "(_ FloatingPoint 11 53)"
}

// Term is an SMT-LIB2 expression with its sort.
type Term struct {
	S    string
	Sort Sort
	// lenOf is set for s.length terms: the SMT spelling of s.
	lenOf string
	// lit is set for numeric literals.
	lit *float64
}

// Num encodes a float64 by its exact bit pattern, so the term denotes the very
// double JavaScript produces for the literal.
func Num(v float64) Term {
	switch {
	case math.IsNaN(v):
		return Term{S: "(_ NaN 11 53)", Sort: Float}
	case math.IsInf(v, 1):
		return Term{S: "(_ +oo 11 53)", Sort: Float}
	case math.IsInf(v, -1):
		return Term{S: "(_ -oo 11 53)", Sort: Float}
	}
	bits := math.Float64bits(v)
	sign := bits >> 63
	exp := (bits >> 52) & 0x7ff
	mant := bits & ((1 << 52) - 1)
	lit := v
	return Term{S: fmt.Sprintf("(fp #b%01b #b%011b #b%052b)", sign, exp, mant), Sort: Float, lit: &lit}
}

// StrLit encodes a string literal. Characters outside printable ASCII use the
// \u{...} escape of SMT-LIB 2.6.
func StrLit(s string) Term {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`""`)
		case r >= 0x20 && r < 0x7f && r != '\\':
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, `\u{%x}`, r)
		}
	}
	b.WriteByte('"')
	return Term{S: b.String(), Sort: Str}
}

// BoolLit encodes true or false.
func BoolLit(v bool) Term {
	if v {
		return Term{S: "true", Sort: Bool}
	}
	return Term{S: "false", Sort: Bool}
}

// Var references a declared constant.
func Var(name string, s Sort) Term { return Term{S: name, Sort: s} }

func app(sort Sort, head string, args ...Term) Term {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, head)
	for _, a := range args {
		parts = append(parts, a.S)
	}
	return Term{S: "(" + strings.Join(parts, " ") + ")", Sort: sort}
}

// Arith applies a JavaScript arithmetic operator (+ - * /) to two doubles.
func Arith(op string, a, b Term) Term {
	head := map[string]string{"+": "fp.add RNE", "-": "fp.sub RNE", "*": "fp.mul RNE", "/": "fp.div RNE"}[op]
	return app(Float, head, a, b)
}

// Neg is JavaScript unary minus.
func Neg(a Term) Term { return app(Float, "fp.neg", a) }

// Compare applies a JavaScript relational operator to two doubles. NaN
// compares false, and +0 === -0, exactly as in JavaScript.
func Compare(op string, a, b Term) Term {
	if t, ok := compareLength(op, a, b); ok {
		return t
	}
	switch op {
	case "<":
		return app(Bool, "fp.lt", a, b)
	case "<=":
		return app(Bool, "fp.leq", a, b)
	case ">":
		return app(Bool, "fp.gt", a, b)
	case ">=":
		return app(Bool, "fp.geq", a, b)
	case "===":
		return app(Bool, "fp.eq", a, b)
	case "!==":
		return Not(app(Bool, "fp.eq", a, b))
	}
	panic("smt: unknown comparison " + op)
}

// Eq is SMT equality, used for strings and booleans (JavaScript === on equal sorts).
func Eq(a, b Term) Term { return app(Bool, "=", a, b) }

// And, Or and Not are boolean connectives.
func And(ts ...Term) Term {
	if len(ts) == 0 {
		return BoolLit(true)
	}
	if len(ts) == 1 {
		return ts[0]
	}
	return app(Bool, "and", ts...)
}
func Or(ts ...Term) Term {
	if len(ts) == 0 {
		return BoolLit(false)
	}
	if len(ts) == 1 {
		return ts[0]
	}
	return app(Bool, "or", ts...)
}
func Not(a Term) Term  { return app(Bool, "not", a) }

// Ite is the conditional operator.
func Ite(c, a, b Term) Term { return app(a.Sort, "ite", c, a, b) }

// Concat is string concatenation.
func Concat(a, b Term) Term { return app(Str, "str.++", a, b) }

// Length is the length of a string as a double. Note: SMT strings count
// Unicode code points, JavaScript counts UTF-16 code units; they agree on
// emptiness and on all strings without astral-plane characters.
func Length(s Term) Term {
	return Term{S: "((_ to_fp 11 53) RNE (to_real (str.len " + s.S + ")))", Sort: Float, lenOf: s.S}
}

// compareLength decides s.length <op> literal in integer arithmetic. The
// length is a non-negative integer below 2^53, so it converts to a double
// exactly and comparing it with an integer literal in Int is equivalent to
// the Float64 comparison. Mixing the string and floating-point theories
// otherwise makes z3 run out of resources on trivial goals.
func compareLength(op string, a, b Term) (Term, bool) {
	flip := map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<=", "===": "===", "!==": "!=="}
	if a.lenOf == "" && b.lenOf != "" {
		a, b, op = b, a, flip[op]
	}
	if a.lenOf == "" || b.lit == nil {
		return Term{}, false
	}
	v := *b.lit
	if math.IsNaN(v) || math.IsInf(v, 0) || v != math.Trunc(v) || math.Abs(v) > 1<<53 {
		return Term{}, false
	}
	n := strconv.FormatInt(int64(math.Abs(v)), 10)
	if v < 0 {
		n = "(- " + n + ")"
	}
	l := "(str.len " + a.lenOf + ")"
	switch op {
	case "===":
		return Term{S: "(= " + l + " " + n + ")", Sort: Bool}, true
	case "!==":
		return Term{S: "(not (= " + l + " " + n + "))", Sort: Bool}, true
	}
	return Term{S: "(" + op + " " + l + " " + n + ")", Sort: Bool}, true
}

// IsFinite is Number.isFinite for a double.
func IsFinite(a Term) Term {
	return Not(Or(app(Bool, "fp.isInfinite", a), app(Bool, "fp.isNaN", a)))
}

// IsInteger is Number.isInteger for a double.
func IsInteger(a Term) Term {
	return And(IsFinite(a), app(Bool, "fp.eq", app(Float, "fp.roundToIntegral RTZ", a), a))
}

// IsNaN is Number.isNaN for a double.
func IsNaN(a Term) Term { return app(Bool, "fp.isNaN", a) }

// MathCall encodes the JavaScript Math builtins the analyser supports, with
// their exact ECMAScript semantics for NaN, infinities and signed zeros.
func MathCall(name string, args []Term) (Term, bool) {
	switch name {
	case "abs":
		if len(args) == 1 {
			return app(Float, "fp.abs", args[0]), true
		}
	case "floor", "ceil", "trunc":
		if len(args) == 1 {
			mode := map[string]string{"floor": "RTN", "ceil": "RTP", "trunc": "RTZ"}[name]
			return app(Float, "fp.roundToIntegral "+mode, args[0]), true
		}
	case "round":
		if len(args) == 1 {
			x := args[0]
			f := app(Float, "fp.roundToIntegral RTN", x)
			half := Num(0.5)
			up := Ite(app(Bool, "fp.geq", Arith("-", x, f), half), Arith("+", f, Num(1)), f)
			// Math.round returns -0 for x in [-0.5, -0].
			negZero := And(app(Bool, "fp.isNegative", x), app(Bool, "fp.geq", x, Num(-0.5)))
			return Ite(negZero, Num(math.Copysign(0, -1)), up), true
		}
	case "min", "max":
		if len(args) == 2 {
			a, b := args[0], args[1]
			lt, gt := "fp.lt", "fp.gt"
			if name == "max" {
				lt, gt = gt, lt
			}
			// On equal operands only the sign of zero can differ: min prefers
			// -0, max prefers +0.
			tie := Ite(app(Bool, "fp.isNegative", a), a, b)
			if name == "max" {
				tie = Ite(app(Bool, "fp.isNegative", a), b, a)
			}
			body := Ite(app(Bool, lt, a, b), a, Ite(app(Bool, gt, a, b), b, tie))
			return Ite(Or(IsNaN(a), IsNaN(b)), Num(math.NaN()), body), true
		}
	}
	return Term{}, false
}

// ApplyPredicate instantiates a contract condition for the value x.
func ApplyPredicate(p *predicate.Predicate, x Term) Term {
	return encodePredicate(p.Root, x)
}

func encodePredicate(e *predicate.Expr, x Term) Term {
	switch e.Kind {
	case predicate.KindNumber:
		return Num(e.Num)
	case predicate.KindBool:
		return BoolLit(e.Bool)
	case predicate.KindBinder:
		return x
	}
	a := e.Args
	switch e.Op {
	case predicate.OpOr:
		return Or(encodePredicate(a[0], x), encodePredicate(a[1], x))
	case predicate.OpAnd:
		return And(encodePredicate(a[0], x), encodePredicate(a[1], x))
	case predicate.OpNot:
		return Not(encodePredicate(a[0], x))
	case predicate.OpNeg:
		return Neg(encodePredicate(a[0], x))
	case predicate.OpLength:
		return Length(encodePredicate(a[0], x))
	case predicate.OpIsInteger:
		return IsInteger(encodePredicate(a[0], x))
	case predicate.OpIsFinite:
		return IsFinite(encodePredicate(a[0], x))
	case predicate.OpAdd, predicate.OpSub, predicate.OpMul, predicate.OpDiv:
		return Arith(string(e.Op), encodePredicate(a[0], x), encodePredicate(a[1], x))
	default:
		return Compare(string(e.Op), encodePredicate(a[0], x), encodePredicate(a[1], x))
	}
}
