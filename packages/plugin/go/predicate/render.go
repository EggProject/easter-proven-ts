package predicate

import (
	"math"
	"strconv"
	"strings"
)

// FormatNumber renders a float64 the way JavaScript's Number.prototype.toString
// does for the values the plugin prints (finite decimal, exponent form outside
// [1e-7, 1e21), Infinity, NaN, and -0 kept visible as "-0").
func FormatNumber(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "Infinity"
	case math.IsInf(v, -1):
		return "-Infinity"
	case v == 0 && math.Signbit(v):
		return "-0"
	}
	abs := math.Abs(v)
	if abs >= 1e21 || (abs < 1e-7 && abs != 0) {
		s := strconv.FormatFloat(v, 'e', -1, 64)
		// Go prints e+06 / e-07; JavaScript prints e+6 / e-7.
		mant, exp, _ := strings.Cut(s, "e")
		sign := exp[0]
		digits := strings.TrimLeft(exp[1:], "0")
		if digits == "" {
			digits = "0"
		}
		return mant + "e" + string(sign) + digits
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Format renders the predicate from its AST in a canonical, fully
// parenthesized form. It is used for messages; it never reproduces the
// original source text.
func (p *Predicate) Format() string { return format(p.Root, p.Base.Binder()) }

func format(e *Expr, binder string) string {
	switch e.Kind {
	case KindNumber:
		return FormatNumber(e.Num)
	case KindBool:
		if e.Bool {
			return "true"
		}
		return "false"
	case KindBinder:
		return binder
	}
	a := e.Args
	switch e.Op {
	case OpNot:
		return "!" + format(a[0], binder)
	case OpNeg:
		return "-" + format(a[0], binder)
	case OpIsInteger, OpIsFinite:
		return string(e.Op) + "(" + format(a[0], binder) + ")"
	case OpLength:
		return format(a[0], binder) + ".length"
	}
	l, r := format(a[0], binder), format(a[1], binder)
	if a[0].Kind == KindApply && (a[0].Op == OpOr || (a[0].Op == OpAnd && e.Op == OpOr)) && e.Op != a[0].Op {
		l = "(" + l + ")"
	}
	if a[1].Kind == KindApply && (a[1].Op == OpOr || a[1].Op == OpAnd) && e.Op != a[1].Op {
		r = "(" + r + ")"
	}
	return l + " " + string(e.Op) + " " + r
}

// JS generates a JavaScript boolean expression that evaluates the predicate
// for the value held in the identifier v. The output uses only operators and
// the `length` of a string primitive: no global object (Number, Math, ...) is
// referenced, so user code that patches globals or prototypes cannot change
// what a runtime check accepts. A typeof guard is always included.
func (p *Predicate) JS(v string) string {
	guard := "typeof " + v + ` === "number"`
	if p.Base == BaseString {
		guard = "typeof " + v + ` === "string"`
	}
	return "(" + guard + " && " + js(p.Root, v) + ")"
}

func js(e *Expr, v string) string {
	switch e.Kind {
	case KindNumber:
		return "(" + FormatNumber(e.Num) + ")"
	case KindBool:
		if e.Bool {
			return "true"
		}
		return "false"
	case KindBinder:
		return v
	}
	a := e.Args
	switch e.Op {
	case OpNot:
		return "(!" + js(a[0], v) + ")"
	case OpNeg:
		return "(-" + js(a[0], v) + ")"
	case OpLength:
		return "(" + js(a[0], v) + ".length)"
	case OpIsFinite:
		x := js(a[0], v)
		return "(" + x + " - " + x + " === 0)"
	case OpIsInteger:
		x := js(a[0], v)
		return "(" + x + " - " + x + " === 0 && " + x + " % 1 === 0)"
	}
	return "(" + js(a[0], v) + " " + string(e.Op) + " " + js(a[1], v) + ")"
}
