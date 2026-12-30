package smt

import (
	"math"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The operations of this file have no exact term that z3 decides within its
// limit, or no exact value in ECMAScript. Each one is described for a result
// that is a constant of its own: the facts are what the proof takes as true for
// every operand, and the witness is a condition under which the constant is the
// very value JavaScript gives, so that a counterexample that satisfies it is
// real.
//
// For ** and the logarithms some facts are an assumption about the engines and
// not a rule of ECMAScript. The standard calls these results
// implementation-approximated (Terms and Definitions): it recommends the exact
// value as the ideal and leaves the result to the implementation, its sign and
// its finiteness too. TestDescribedOperationsMatchNode compares the facts with
// Node.js.

// Approximation describes the result of an operation.
type Approximation struct {
	Facts   []Term
	Witness Term
}

// Remainder describes the JavaScript operator % (ECMAScript,
// Number::remainder), whose sign is that of the dividend. fp.rem of SMT-LIB
// rounds the quotient to the nearest integer instead of truncating it, and z3
// did not decide an encoding with it. A quotient below 2^53 truncates to an
// integer that a double holds, and one fused multiplication and addition then
// gives the exact remainder: that is the witness.
func Remainder(dividend, divisor, result Term) Approximation {
	quotient := apply(Float, "fp.roundToIntegral RTZ", apply(Float, "fp.div RTZ", dividend, divisor))
	undefined := Or(IsNaN(dividend), IsNaN(divisor), isInfinite(dividend), isZero(divisor))
	exact := apply(Float, "fp.fma RNE", Negate(quotient), divisor, dividend)

	bounds := implies(Not(undefined), And(
		apply(Boolean, floatLessThan, absolute(result), absolute(divisor)),
		apply(Boolean, floatLessOrEqual, absolute(result), absolute(dividend)),
		same(IsNegative(result), IsNegative(dividend)),
		implies(apply(Boolean, floatLessThan, absolute(dividend), absolute(divisor)), same(result, dividend)),
		implies(And(IsInteger(dividend), IsInteger(divisor)), IsInteger(result)),
	))
	made := bounds.madeFrom()
	made.remainder = &remainderOf{dividend: dividend, divisor: divisor, result: result}
	bounds.origin = &made

	return Approximation{
		Facts: []Term{same(IsNaN(result), undefined), bounds},
		Witness: Or(undefined, isInfinite(divisor), And(
			apply(Boolean, floatLessThan, absolute(quotient), Number(exactIntegerBound)),
			apply(Boolean, floatEqual, result, exact),
		)),
	}
}

// Power describes the JavaScript operator ** (ECMAScript,
// Number::exponentiate). The standard states the result for a base or an
// exponent that is zero, infinite or NaN, and that a negative base with a finite
// exponent that is no integer gives NaN. It leaves every other result to the
// implementation: that this result is not NaN and has the sign of the exact
// power is an assumption about the engines, and so is the overflow of the
// witness.
func Power(base, exponent, result Term) Approximation {
	const (
		one = 1
		two = 2
		// overflowingBase is 2^512: its square and every higher power is at least
		// 2^1024, above the largest double.
		overflowingBase = 0x1p512
	)

	unit := apply(Boolean, floatEqual, absolute(base), Number(one))
	aboveUnit := apply(Boolean, floatGreaterThan, absolute(base), Number(one))
	isOdd := And(IsInteger(exponent), Not(IsInteger(Arithmetic("/", exponent, Number(two)))))
	positive := apply(Boolean, floatGreaterThan, exponent, Number(settings.Zero))
	notANumber := Or(
		IsNaN(exponent),
		And(IsNaN(base), Not(isZero(exponent))),
		And(unit, isInfinite(exponent)),
		And(IsFinite(base), apply(Boolean, floatLessThan, base, Number(settings.Zero)), IsFinite(exponent),
			Not(IsInteger(exponent))),
	)
	// The result is infinite or zero where the magnitude of the power has no
	// bound, or is zero.
	extreme := Or(isZero(base), isInfinite(base), isInfinite(exponent))
	unbounded := IfThenElse(
		isInfinite(exponent),
		same(aboveUnit, positive),
		same(isInfinite(base), positive),
	)
	overflow := And(
		IsFinite(base), apply(Boolean, floatGreaterOrEqual, base, Number(overflowingBase)),
		IsFinite(exponent), apply(Boolean, floatGreaterOrEqual, exponent, Number(two)),
		same(result, Number(math.Inf(settings.PositiveSign))),
	)

	return Approximation{
		Facts: []Term{
			same(IsNaN(result), notANumber),
			implies(isZero(exponent), same(result, Number(one))),
			implies(And(Not(notANumber), Not(isZero(exponent))), And(
				same(IsNegative(result), And(IsNegative(base), isOdd)),
				implies(extreme, IfThenElse(unbounded, isInfinite(result), isZero(result))),
			)),
		},
		Witness: Or(notANumber, isZero(exponent), extreme, overflow),
	}
}

// logarithm describes one logarithm of Math by the arguments for which
// ECMAScript states its result.
type logarithm struct {
	// pole is the argument whose logarithm is -Infinity; below it, it is NaN.
	pole float64
	// root is the argument whose logarithm is 0.
	root float64
}

func logarithms() map[string]logarithm {
	const (
		one      = 1
		minusOne = -1
	)

	natural := logarithm{pole: settings.Zero, root: one}

	return map[string]logarithm{
		"log": natural, "log2": natural, "log10": natural, "log1p": {pole: minusOne, root: settings.Zero},
	}
}

// Logarithm describes Math.log, Math.log2, Math.log10 and Math.log1p. The
// standard states the result for the pole, the root, Infinity, NaN and an
// argument below the pole, and leaves every other one to the implementation:
// that this result is finite, not negative above the root and not positive
// below it is an assumption about the engines.
func Logarithm(name string, argument, result Term) (Approximation, bool) {
	var none Approximation

	described, found := logarithms()[name]
	if !found {
		return none, false
	}

	pole, root, zeroTerm := Number(described.pole), Number(described.root), Number(settings.Zero)
	infinity := Number(math.Inf(settings.PositiveSign))
	notANumber := Or(IsNaN(argument), apply(Boolean, floatLessThan, argument, pole))
	atPole := apply(Boolean, floatEqual, argument, pole)
	atRoot := apply(Boolean, floatEqual, argument, root)
	above := apply(Boolean, floatGreaterThan, argument, root)
	below := And(apply(Boolean, floatGreaterThan, argument, pole), apply(Boolean, floatLessThan, argument, root))
	atInfinity := same(argument, infinity)

	valueAtRoot := zeroTerm
	if described.root == settings.Zero {
		// Math.log1p keeps the sign of a zero.
		valueAtRoot = argument
	}

	return Approximation{
		Facts: []Term{
			same(IsNaN(result), notANumber),
			implies(atPole, same(result, Number(math.Inf(settings.NegativeSign)))),
			implies(atRoot, same(result, valueAtRoot)),
			implies(atInfinity, same(result, infinity)),
			implies(And(above, Not(atInfinity)),
				And(IsFinite(result), apply(Boolean, floatGreaterOrEqual, result, zeroTerm))),
			implies(below, And(IsFinite(result), apply(Boolean, floatLessOrEqual, result, zeroTerm))),
		},
		Witness: Or(notANumber, atPole, atRoot, atInfinity),
	}, true
}

// FromBigInteger describes Number(value) for a value of the type bigint: the
// nearest double, which is an integer or infinite, never NaN and never -0. Each
// of these doubles is the result for some value: an integer for itself, and an
// infinite one for 2n ** 1024n and its negative.
func FromBigInteger(result Term) Approximation {
	return Approximation{
		Facts: []Term{
			Or(IsInteger(result), isInfinite(result)),
			Not(same(result, Number(math.Copysign(settings.Zero, settings.NegativeSign)))),
		},
		Witness: BooleanLiteral(true),
	}
}

// AsBigInteger is a number that a counterexample shows as the value of the type
// bigint that Number converts to it.
func AsBigInteger(number Term) Term {
	made := number.madeFrom()
	made.bigInteger = true
	number.origin = &made

	return number
}
