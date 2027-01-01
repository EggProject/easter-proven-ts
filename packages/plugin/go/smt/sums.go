package smt

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The SMT-LIB2 spellings of a sum, a difference and the rounding to an integer.
const (
	sumHead        = "fp.add"
	differenceHead = "fp.sub"
	roundingHead   = "fp.roundToIntegral"
)

// place is where a term stands: inside of a rounding or not.
type place int

const (
	outsideOfARounding place = iota
	insideOfARounding
)

// wholeSums finds the sums and differences of which a query asks whether they are
// integers, and states a fact about each: integers have an integral sum. z3 would derive it
// from the circuit that adds and the one that rounds. The difference of two safe integers,
// whichever is larger, then took more than 80,000,000 steps in two of five variants of the
// same query, and with the fact it takes at most 27,000,000. A sum that no such question is
// about gets no fact, because there it only costs steps. In a query with more of these sums than
// settings.MaximumSumFacts only those of the goal get one, and none when they are too many too.
type wholeSums struct {
	// seen are the names of the parts that were read, at each place.
	seen  map[place]map[string]bool
	known map[string]bool
	facts []Term
}

// sumFacts are the facts about the sums in formulas, of which one is the goal. mentioned are
// the symbols of these.
func sumFacts(formulas []Term, goal Term, mentioned map[string]bool) []Term {
	if !mentioned[roundingHead] || !mentioned[sumHead] && !mentioned[differenceHead] {
		return nil
	}

	// The sums that a function asks about elsewhere do not take the facts from the goal.
	for _, asked := range [][]Term{formulas, {goal}} {
		if facts := factsIn(asked); len(facts) <= settings.MaximumSumFacts {
			return facts
		}
	}

	return nil
}

// factsIn are the facts about all sums inside of a rounding in formulas.
func factsIn(formulas []Term) []Term {
	found := wholeSums{
		seen:  map[place]map[string]bool{outsideOfARounding: {}, insideOfARounding: {}},
		known: map[string]bool{}, facts: nil,
	}
	for _, formula := range formulas {
		found.read(formula, outsideOfARounding)
	}

	return found.facts
}

// read looks for sums in a term at a place.
func (found *wholeSums) read(current Term, where place) {
	if used := current.uses.find(current.Text); used != nil {
		if !found.seen[where][used.name] {
			found.seen[where][used.name] = true
			found.read(used.content, where)
		}

		return
	}

	parts := listParts(current.Text)
	if where == insideOfARounding && isSum(parts) {
		found.add(current, termWith(parts[leftOfOperation], Float, current.uses),
			termWith(parts[rightOfOperation], Float, current.uses))
	}

	if slices.Contains(parts, roundingHead) {
		where = insideOfARounding
	}

	for _, part := range parts {
		found.read(termWith(part, current.Sort, current.uses), where)
	}
}

// isSum reports whether the parts of an operation are those of a sum or a difference.
func isSum(parts []string) bool {
	return len(parts) == operationLength &&
		slices.Contains([]string{sumHead, differenceHead}, parts[settings.FirstElement])
}

// add states the fact about a sum or a difference, once.
func (found *wholeSums) add(sum, left, right Term) {
	if found.known[sum.Text] {
		return
	}

	found.known[sum.Text] = true
	found.facts = append(found.facts, sumFact(sum, left, right))
}

// sumFact is true of the sum and of the difference of any two doubles: for integers the exact
// one is an integer, which is a double up to 2^53, and above it every double is an integer.
func sumFact(sum, left, right Term) Term {
	return implies(And(IsInteger(left), IsInteger(right), Not(isInfinite(sum))), IsInteger(sum))
}
