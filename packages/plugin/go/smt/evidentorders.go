package smt

import (
	"maps"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// keepOrder stores the possible outcomes of a comparison.
func (known *facts) keepOrder(left, right string, possible outcomes) {
	if known.orders[left] == nil {
		known.orders[left] = map[string]outcomes{}
	}

	known.orders[left][right] = possible
}

// orderSum stores how a sum that is compared with a number stands to what it is made of, so that an
// order can go through it: from place >= start + 1 follows place > start.
func (search *evidence) orderSum(known *facts, sum string) {
	head, arguments := search.partsOf(sum)
	if head != floatAdd && head != floatSubtract {
		return
	}

	for _, operand := range arguments[leftOperand:] {
		operand = search.chosen(known, operand)
		before := known.orderOf(sum, operand)

		if possible := before & search.compare(known, sum, operand); possible != before && possible != noOutcome {
			known.keepOrder(sum, operand, possible)
			known.keepOrder(operand, sum, possible.flipped())
			known.change()
		}
	}
}

// largerThan are the numbers that a stored order says are not smaller than a number, each with the
// possible outcomes of its comparison.
func (known *facts) largerThan(number string) map[string]outcomes {
	larger := map[string]outcomes{}

	for current := known; current != nil; current = current.around {
		for other := range maps.Keys(current.orders[number]) {
			if order := known.orderOf(number, other); order&(greater|unordered) == noOutcome {
				larger[other] = order
			}
		}
	}

	return larger
}

// orderThrough are the possible outcomes of a comparison by the numbers that stand between both
// sides: from first <= middle and middle < second follows first < second. A number stands in no order
// with itself, because it can be NaN.
func (known *facts) orderThrough(left, right string) outcomes {
	if left == right {
		return everyOutcome
	}

	return known.reaches(left, right) & known.reaches(right, left).flipped()
}

// reaches follows the stored orders from the smaller number to the larger one. That two numbers are the
// same is found in both directions. A number is followed again only when it turns out not to be the
// same as the first one, so the result does not depend on the order of the steps.
func (known *facts) reaches(smaller, larger string) outcomes {
	reached := map[string]outcomes{smaller: less | equal}

	for waiting := []string{smaller}; len(waiting) > settings.EmptyLength; {
		current := waiting[settings.FirstElement]
		waiting = waiting[settings.FirstElement+singleTerm:]

		for next, step := range known.largerThan(current) {
			if after := less | reached[current]&step; !reached[next].isAsExactAs(after) {
				reached[next] = after
				waiting = append(waiting, next)
			}
		}
	}

	if after, isReached := reached[larger]; isReached {
		return after
	}

	return everyOutcome
}

// isAsExactAs reports whether outcomes were found before that allow no more than others.
func (possible outcomes) isAsExactAs(others outcomes) bool {
	return possible != noOutcome && possible&^others == noOutcome
}
