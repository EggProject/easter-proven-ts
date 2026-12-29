package smt

import (
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// middle is a number between two others, as a binary search or a bisection calculates it.
type middle struct {
	low, high string
	// isStrict says that the number is neither of the two.
	isBelowHigh, isAboveLow bool
}

// middleOf reads (low + high) / 2 and low + part of (high - low), where the first number is
// proven to be no larger than the second one. With 2 * low <= low + high <= 2 * high, which
// rounding to the nearest never turns around, and because 2 * low and 2 * high are doubles, the
// half lies between both. A part that a division by at least 2 leaves is no larger than
// high - low, also where this difference is rounded. Nothing may be infinite
// (https://docs.oracle.com/cd/E19957-01/806-3568/ncg_goldberg.html).
func (search *evidence) middleOf(known *facts, text string) (middle, bool) {
	head, arguments := search.partsOf(text)

	switch {
	case head == floatDivide && arguments[settings.FirstArgument] == roundToNearest &&
		search.rangeOf(known, arguments[rightOperand]) == onlyNumber(halves):
		return search.halfOfSum(known, arguments[leftOperand])
	case head == floatAdd && arguments[settings.FirstArgument] == roundToNearest:
		if found, isMiddle := search.partOfDifference(known, arguments[leftOperand], arguments[rightOperand]); isMiddle {
			return found, true
		}

		return search.partOfDifference(known, arguments[rightOperand], arguments[leftOperand])
	default:
		return middle{low: "", high: "", isBelowHigh: false, isAboveLow: false}, false
	}
}

// halves is the number of parts into which a middle divides a distance.
const halves = 2

// halfOfSum is middleOf for the half of a sum, whose two sides can stand in any order.
func (search *evidence) halfOfSum(known *facts, sum string) (middle, bool) {
	none := middle{low: "", high: "", isBelowHigh: false, isAboveLow: false}

	head, arguments := search.partsOf(sum)
	if head != floatAdd || arguments[settings.FirstArgument] != roundToNearest ||
		!search.rangeOf(known, sum).isFinite() {
		return none, false
	}

	low, high := search.chosen(known, arguments[leftOperand]), search.chosen(known, arguments[rightOperand])

	order := search.compare(known, low, high)
	if order&(greater|unordered) != noOutcome {
		low, high, order = high, low, order.flipped()
	}

	if order&(greater|unordered) != noOutcome {
		return none, false
	}

	isStrict := order == less && search.isExact(known, sum, low, high)

	return middle{low: low, high: high, isBelowHigh: isStrict, isAboveLow: isStrict}, true
}

// partOfDifference is middleOf for low + part, where the part is high - low divided by at least 2
// and possibly rounded to an integer that is no larger.
func (search *evidence) partOfDifference(known *facts, start, part string) (middle, bool) {
	none := middle{low: "", high: "", isBelowHigh: false, isAboveLow: false}

	head, arguments := search.partsOf(part)
	if head == roundToIntegral && (arguments[settings.FirstArgument] == roundDown ||
		arguments[settings.FirstArgument] == roundToZero) {
		head, arguments = search.partsOf(arguments[len(arguments)-singleTerm])
	}

	if head != floatDivide || arguments[settings.FirstArgument] != roundToNearest ||
		search.rangeOf(known, arguments[rightOperand]).low < halves {
		return none, false
	}

	difference := arguments[leftOperand]

	head, arguments = search.partsOf(difference)
	if head != floatSubtract || arguments[settings.FirstArgument] != roundToNearest ||
		!search.rangeOf(known, difference).isFinite() {
		return none, false
	}

	low, high := search.chosen(known, arguments[rightOperand]), search.chosen(known, arguments[leftOperand])

	order := search.compare(known, low, high)
	if low != search.chosen(known, start) || order&(greater|unordered) != noOutcome {
		return none, false
	}

	return middle{
		low: low, high: high, isBelowHigh: order == less && search.isExact(known, difference, low, high), isAboveLow: false,
	}, true
}

// isExact reports whether a sum or a difference of two integers is so small that it is not rounded,
// and neither is a sum of one of them with a part of it.
func (search *evidence) isExact(known *facts, result, low, high string) bool {
	for _, text := range []string{result, low, high} {
		current := search.rangeOf(known, text)
		if !current.isIntegral || current.mayBeNaN || current.magnitude().high > exactIntegerBound/halves {
			return false
		}
	}

	return true
}

// comparedMiddle are the possible outcomes of the comparison of a middle with a number.
func (search *evidence) comparedMiddle(known *facts, left, right string) outcomes {
	found, isMiddle := search.middleOf(known, left)
	if !isMiddle {
		return everyOutcome
	}

	possible := everyOutcome

	if search.compare(known, found.low, right)&less == noOutcome {
		possible &^= less
		if found.isAboveLow {
			possible &^= equal
		}
	}

	if search.compare(known, found.high, right)&greater == noOutcome {
		possible &^= greater
		if found.isBelowHigh {
			possible &^= equal
		}
	}

	return possible
}

// comparedInteger are the possible outcomes of the comparison of a number rounded to an integer
// with another one. Rounding never turns an order around and leaves an integer as it is, rounding
// down makes nothing larger, and rounding up nothing smaller.
func (search *evidence) comparedInteger(known *facts, left, right string) outcomes {
	head, arguments := search.partsOf(left)
	if head != roundToIntegral {
		return everyOutcome
	}

	mode := arguments[settings.FirstArgument]
	order := search.compare(known, arguments[len(arguments)-singleTerm], right)
	keepsOrder := search.rangeOf(known, right).isIntegral
	possible := everyOutcome

	if order&greater == noOutcome && (keepsOrder || mode == roundDown) {
		possible &^= greater
	}

	if order&less == noOutcome && (keepsOrder || mode == roundUp) {
		possible &^= less
	}

	if mode == roundDown && order&(greater|equal) == noOutcome || mode == roundUp && order&(less|equal) == noOutcome {
		possible &^= equal
	}

	return possible
}

// EvidentInCases reports whether a goal follows from the hypotheses of a query by the ranges of
// the numbers, when each condition of a choice in the goal is looked at in both cases. The number of
// the cases has a limit, and the number of steps is the one of every question.
func EvidentInCases(query *Query, goal Term) bool {
	search := newEvidence(query, []Term{goal})
	known := search.stated(query.Hypotheses)
	search.steps = settings.EvidentSteps

	var chosen []string

	for _, hypothesis := range query.Hypotheses {
		if HasPart(hypothesis, []string{settings.OpenParenthesis + listChoice + settings.Space}) {
			chosen = append(chosen, hypothesis.Text)
		}
	}

	return search.provesInCases(known, chosen, goal.Text, settings.EvidentCases)
}

// EndsOf are the smallest and the largest number that a term can be by the hypotheses of a query,
// which are the infinities when nothing is known.
func EndsOf(query *Query, asked Term) (float64, float64) {
	search := newEvidence(query, []Term{asked})
	known := search.rangeOf(search.stated(query.Hypotheses), asked.Text)

	if !known.hasNumber() {
		return negativeInfinity(), positiveInfinity()
	}

	return known.low, known.high
}

// provesInCases is EvidentInCases for the facts of one case. The hypotheses with a choice say more
// when a condition is known.
func (search *evidence) provesInCases(known *facts, chosen []string, text string, cases int) bool {
	if search.proves(known, text, holds) {
		return true
	}

	if cases == settings.EmptyLength || search.isOver() {
		return false
	}

	condition := search.openCondition(known, text)
	if condition == "" {
		return false
	}

	for _, value := range []truth{holds, fails} {
		branch := newFacts(known)
		search.assume(branch, condition, value)
		search.assumeEach(branch, chosen, holds)

		if !branch.impossible && !search.provesInCases(branch, chosen, text, cases-singleTerm) {
			return false
		}
	}

	return true
}

// openCondition is the first condition of a choice in a term that the facts do not decide, or "".
func (search *evidence) openCondition(known *facts, text string) string {
	head, arguments := search.partsOf(text)
	if head == "" || search.isOver() {
		return ""
	}

	if head == listChoice && search.truthOf(known, arguments[settings.FirstArgument]) == open {
		return arguments[settings.FirstArgument]
	}

	for _, part := range arguments {
		if found := search.openCondition(known, part); found != "" {
			return found
		}
	}

	return ""
}
