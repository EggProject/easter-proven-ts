package smt

import (
	"slices"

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
func (search *evidence) middleOf(known *facts, text string) *middle {
	head, arguments := search.partsOf(text)

	switch {
	case head == floatDivide && arguments[settings.FirstArgument] == roundToNearest &&
		search.rangeOf(known, arguments[rightOperand]) == onlyNumber(halves):
		return search.halfOfSum(known, arguments[leftOperand])
	case head == floatAdd && arguments[settings.FirstArgument] == roundToNearest:
		if found := search.partOfDifference(known, arguments[leftOperand], arguments[rightOperand]); found != nil {
			return found
		}

		return search.partOfDifference(known, arguments[rightOperand], arguments[leftOperand])
	default:
		return nil
	}
}

// halves is the number of parts into which a middle divides a distance.
const halves = 2

// halfOfSum is middleOf for the half of a sum, whose two sides can stand in any order.
func (search *evidence) halfOfSum(known *facts, sum string) *middle {
	ends := search.endsOf(known, sum, floatAdd)
	if ends == nil {
		return nil
	}

	low, high := ends[settings.FirstElement], ends[singleTerm]

	order := search.compare(known, low, high)
	if order&(greater|unordered) != noOutcome {
		low, high, order = high, low, order.flipped()
	}

	if order&(greater|unordered) != noOutcome {
		return nil
	}

	isStrict := order == less && search.areExact(known, exactIntegerBound/halves, sum, low, high)

	return &middle{low: low, high: high, isBelowHigh: isStrict, isAboveLow: isStrict}
}

// endsOf are the two sides of a sum or a difference that is finite and rounded to the nearest, or
// nil.
func (search *evidence) endsOf(known *facts, text, operation string) []string {
	head, arguments := search.partsOf(text)
	if head != operation || arguments[settings.FirstArgument] != roundToNearest ||
		!search.rangeOf(known, text).isFinite() {
		return nil
	}

	return []string{search.chosen(known, arguments[leftOperand]), search.chosen(known, arguments[rightOperand])}
}

// partOfDifference is middleOf for low + part, where the part is high - low divided by at least 2
// and possibly rounded to an integer that is no larger.
func (search *evidence) partOfDifference(known *facts, start, part string) *middle {
	difference := search.dividedByTwo(known, part)

	ends := search.endsOf(known, difference, floatSubtract)
	if ends == nil {
		return nil
	}

	high, low := ends[settings.FirstElement], ends[singleTerm]

	order := search.compare(known, low, high)
	if low != search.chosen(known, start) || order&(greater|unordered) != noOutcome {
		return nil
	}

	// An integer part gives an integer sum between both, which no safe integer rounds.
	bound := float64(exactIntegerBound / halves)
	if head, _ := search.partsOf(part); head == roundToIntegral {
		bound = exactIntegerBound
	}

	return &middle{
		low: low, high: high, isAboveLow: false,
		isBelowHigh: order == less && search.areExact(known, bound, difference, low, high),
	}
}

// dividedByTwo is what a term divides by at least 2, also where the result is rounded to an integer
// that is no larger, or "".
func (search *evidence) dividedByTwo(known *facts, part string) string {
	head, arguments := search.partsOf(part)
	if head == roundToIntegral && (arguments[settings.FirstArgument] == roundDown ||
		arguments[settings.FirstArgument] == roundToZero) {
		head, arguments = search.partsOf(arguments[len(arguments)-singleTerm])
	}

	if head != floatDivide || arguments[settings.FirstArgument] != roundToNearest ||
		search.rangeOf(known, arguments[rightOperand]).low < halves {
		return ""
	}

	return arguments[leftOperand]
}

// areExact reports whether two integers and their sum or difference are integers up to a bound that
// is so small that a calculation with them is not rounded.
func (search *evidence) areExact(known *facts, bound float64, numbers ...string) bool {
	for _, text := range numbers {
		current := search.rangeOf(known, text)
		if !current.isIntegral || current.mayBeNaN || current.magnitude().high > bound {
			return false
		}
	}

	return true
}

// comparedMiddle are the possible outcomes of the comparison of a middle with a number.
func (search *evidence) comparedMiddle(known *facts, left, right string) outcomes {
	found := search.middleOf(known, left)
	if found == nil {
		return everyOutcome
	}

	excluded := noOutcome

	if search.compare(known, found.low, right)&less == noOutcome {
		excluded |= less
		if found.isAboveLow {
			excluded |= equal
		}
	}

	if search.compare(known, found.high, right)&greater == noOutcome {
		excluded |= greater
		if found.isBelowHigh {
			excluded |= equal
		}
	}

	return everyOutcome &^ excluded
}

// comparedInteger are the possible outcomes of the comparison of a number rounded to an integer
// with another one. Rounding never turns an order around and leaves an integer as it is, rounding
// down makes nothing larger, and rounding up nothing smaller.
func (search *evidence) comparedInteger(known *facts, left, right string) outcomes {
	head, arguments := search.partsOf(left)
	if head != roundToIntegral {
		return everyOutcome
	}

	order := search.compare(known, arguments[len(arguments)-singleTerm], right)

	possible := everyOutcome
	if search.rangeOf(known, right).isIntegral {
		possible = order | equal | unordered
	}

	switch arguments[settings.FirstArgument] {
	case roundDown:
		return possible & order.awayFrom(greater)
	case roundUp:
		return possible & order.awayFrom(less)
	default:
		return possible
	}
}

// awayFrom are the possible outcomes after the first number moved away from one outcome, or not at
// all.
func (possible outcomes) awayFrom(outcome outcomes) outcomes {
	result := everyOutcome

	if possible&outcome == noOutcome {
		result &^= outcome
	}

	if possible&(outcome|equal) == noOutcome {
		result &^= equal
	}

	return result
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

// Ends are the smallest and the largest number that a term can be.
type Ends struct{ Low, High float64 }

// EndsOf are the ends of a term by the hypotheses of a query, which are the infinities when nothing
// is known.
func EndsOf(query *Query, asked Term) Ends {
	search := newEvidence(query, []Term{asked})
	known := search.rangeOf(search.stated(query.Hypotheses), asked.Text)

	if !known.hasNumber() {
		return Ends{Low: negativeInfinity(), High: positiveInfinity()}
	}

	return Ends{Low: known.low, High: known.high}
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

	return !slices.ContainsFunc([]truth{holds, fails}, func(value truth) bool {
		branch := newFacts(known)
		search.assume(branch, condition, value)
		search.assumeEach(branch, chosen, holds)

		return !branch.impossible && !search.provesInCases(branch, chosen, text, cases-singleTerm)
	})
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
