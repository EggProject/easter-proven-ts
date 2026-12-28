package smt

import (
	"math"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// numberRange is what is known about a double: NaN when mayBeNaN says so, and otherwise a
// value between low and high, both included. The two zeros are the same here. A range with
// low above high and without NaN has no value.
type numberRange struct {
	low, high float64
	mayBeNaN  bool
	// isIntegral says that every finite value is an integer.
	isIntegral bool
}

func positiveInfinity() float64 { return math.Inf(settings.PositiveSign) }

func negativeInfinity() float64 { return math.Inf(settings.NegativeSign) }

func isWhole(number float64) bool {
	return math.IsInf(number, settings.EitherSign) || number == math.Trunc(number)
}

func anyNumber() numberRange {
	return numberRange{low: negativeInfinity(), high: positiveInfinity(), mayBeNaN: true, isIntegral: false}
}

// noNumber is the range without a value.
func noNumber() numberRange {
	return numberRange{low: positiveInfinity(), high: negativeInfinity(), mayBeNaN: false, isIntegral: true}
}

func onlyNaN() numberRange {
	only := noNumber()
	only.mayBeNaN = true

	return only
}

func onlyNumber(number float64) numberRange {
	if math.IsNaN(number) {
		return onlyNaN()
	}

	return numberRange{low: number, high: number, mayBeNaN: false, isIntegral: isWhole(number)}
}

// hasNumber reports whether the range has a value that is not NaN.
func (known numberRange) hasNumber() bool { return known.low <= known.high }

func (known numberRange) isEmpty() bool { return !known.hasNumber() && !known.mayBeNaN }

func (known numberRange) contains(number float64) bool {
	return known.low <= number && number <= known.high
}

func (known numberRange) hasInfinity() bool {
	return known.contains(positiveInfinity()) || known.contains(negativeInfinity())
}

func (known numberRange) isFinite() bool { return !known.mayBeNaN && !known.hasInfinity() }

// joined has the values of both ranges.
func (known numberRange) joined(other numberRange) numberRange {
	return numberRange{
		low: min(known.low, other.low), high: max(known.high, other.high),
		mayBeNaN: known.mayBeNaN || other.mayBeNaN, isIntegral: known.isIntegral && other.isIntegral,
	}
}

// met has the values that are in both ranges. The ends of a range of integers are integers.
func (known numberRange) met(other numberRange) numberRange {
	result := numberRange{
		low: max(known.low, other.low), high: min(known.high, other.high),
		mayBeNaN: known.mayBeNaN && other.mayBeNaN, isIntegral: known.isIntegral || other.isIntegral,
	}

	if result.isIntegral {
		result.low, result.high = math.Ceil(result.low), math.Floor(result.high)
	}

	return result
}

func (known numberRange) negated() numberRange {
	known.low, known.high = -known.high, -known.low

	return known
}

// sum is the range of fp.add with rounding to the nearest, which never turns the order of
// two results around. The sum of two integers is an integer, also after the rounding: from
// 2^53 on every double is one.
func (known numberRange) sum(other numberRange) numberRange {
	if !known.hasNumber() || !other.hasNumber() {
		return onlyNaN()
	}

	return numberRange{
		low:        numberOr(known.low+other.low, negativeInfinity()),
		high:       numberOr(known.high+other.high, positiveInfinity()),
		isIntegral: known.isIntegral && other.isIntegral,
		mayBeNaN:   known.mayBeNaN || other.mayBeNaN || known.canOppose(other) || other.canOppose(known),
	}
}

// canOppose reports whether this number can be the positive and the other one the negative
// infinity, whose sum is NaN.
func (known numberRange) canOppose(other numberRange) bool {
	return known.contains(positiveInfinity()) && other.contains(negativeInfinity())
}

func numberOr(number, otherwise float64) float64 {
	if math.IsNaN(number) {
		return otherwise
	}

	return number
}

func (known numberRange) difference(other numberRange) numberRange { return known.sum(other.negated()) }

// product is the range of fp.mul.
func (known numberRange) product(other numberRange) numberRange {
	result := known.atEnds(other, func(left, right float64) float64 { return left * right })
	result.isIntegral = known.isIntegral && other.isIntegral
	result.mayBeNaN = known.mayBeNaN || other.mayBeNaN || known.contains(settings.Zero) && other.hasInfinity() ||
		known.hasInfinity() && other.contains(settings.Zero)

	return result
}

// quotient is the range of fp.div by a number that is never 0. Where both sides can be
// infinite, nothing is known.
func (known numberRange) quotient(other numberRange) numberRange {
	if other.contains(settings.Zero) || known.hasInfinity() && other.hasInfinity() {
		return anyNumber()
	}

	result := known.atEnds(other, func(left, right float64) float64 { return left / right })
	result.mayBeNaN = known.mayBeNaN || other.mayBeNaN

	return result
}

// atEnds are the values between the results at the ends of two ranges, which has the least
// and the greatest result of a product and of a quotient. An end that is 0 times an infinity
// stands for the 0 next to it.
func (known numberRange) atEnds(other numberRange, operation func(left, right float64) float64) numberRange {
	if !known.hasNumber() || !other.hasNumber() {
		return onlyNaN()
	}

	first := numberOr(operation(known.low, other.low), settings.Zero)
	second := numberOr(operation(known.low, other.high), settings.Zero)
	third := numberOr(operation(known.high, other.low), settings.Zero)
	fourth := numberOr(operation(known.high, other.high), settings.Zero)

	return numberRange{
		low: min(first, second, third, fourth), high: max(first, second, third, fourth),
		mayBeNaN: false, isIntegral: false,
	}
}

// rounded is the range of a function that rounds to an integer and never turns the order of
// two numbers around.
func (known numberRange) rounded(operation func(number float64) float64) numberRange {
	if known.hasNumber() {
		known.low, known.high = operation(known.low), operation(known.high)
	}

	known.isIntegral = true

	return known
}

func (known numberRange) squareRoot() numberRange {
	result := known.met(numberRange{
		low: settings.Zero, high: positiveInfinity(), mayBeNaN: true, isIntegral: false,
	})
	result.mayBeNaN = known.mayBeNaN || known.hasNumber() && known.low < settings.Zero
	result.isIntegral = false

	if result.hasNumber() {
		result.low, result.high = math.Sqrt(result.low), math.Sqrt(result.high)
	}

	return result
}

func (known numberRange) magnitude() numberRange {
	switch {
	case !known.hasNumber() || known.low >= settings.Zero:
		return known
	case known.high <= settings.Zero:
		return known.negated()
	default:
		known.low, known.high = settings.Zero, max(-known.low, known.high)

		return known
	}
}

// spacing is the distance from the largest magnitude of the range to the next double. No
// two neighbours in the range are further apart.
func (known numberRange) spacing() float64 {
	largest := known.magnitude().high

	return math.Nextafter(largest, positiveInfinity()) - largest
}

// kinds says whether a range has numbers, as the outcome equal, and NaN, as unordered.
func (known numberRange) kinds() outcomes {
	result := noOutcome
	if known.hasNumber() {
		result |= equal
	}

	if known.mayBeNaN {
		result |= unordered
	}

	return result
}

func (known numberRange) truthOfInfinite() truth {
	switch {
	case !known.hasInfinity():
		return fails
	case !known.mayBeNaN && known.low == known.high:
		return holds
	default:
		return open
	}
}

// truthOfNegative is the value of fp.isNegative, which is open for a zero, because a range
// does not know its sign.
func (known numberRange) truthOfNegative() truth {
	switch {
	case !known.hasNumber() || known.low > settings.Zero:
		return fails
	case known.high < settings.Zero && !known.mayBeNaN:
		return holds
	default:
		return open
	}
}

// reached has the numbers whose comparison with a number of the range can have the
// outcomes.
func (known numberRange) reached(possible outcomes) numberRange {
	result := anyNumber()
	result.mayBeNaN = possible&unordered != noOutcome

	if result.mayBeNaN && known.mayBeNaN {
		return result
	}

	low, high := known.low, known.high
	if possible&equal == noOutcome {
		low, high = math.Nextafter(low, positiveInfinity()), math.Nextafter(high, negativeInfinity())
	}

	if possible&greater == noOutcome {
		result.high = high
	}

	if possible&less == noOutcome {
		result.low = low
	}

	result.isIntegral = possible == equal && known.isIntegral

	return result
}

// compared are the possible outcomes of the comparison of two different numbers.
func (known numberRange) compared(other numberRange) outcomes {
	possible := (known.kinds() | other.kinds()) & unordered
	if !known.hasNumber() || !other.hasNumber() {
		return possible
	}

	if known.met(other).hasNumber() {
		possible |= equal
	}

	if known.low < other.high {
		possible |= less
	}

	if known.high > other.low {
		possible |= greater
	}

	return possible
}
