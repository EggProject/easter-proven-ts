package smt

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// opposites is how many parts two compared numbers are.
const opposites = 2

// comparison is a comparison of two sums of integers, written as parts <= limit. For integers
// left < right is left <= right - 1.
type comparison struct {
	term  Term
	sum   integerSum
	limit int64
}

// ofSums reports whether the comparison has a sum, which z3 does not know without its facts.
func (current *comparison) ofSums() bool { return len(current.sum.sums) > settings.EmptyLength }

// comparisonsIn are the comparisons of two sums of integers in formulas, in their order.
func (naming *namedSums) comparisonsIn(formulas ...Term) []comparison {
	var found []comparison

	seen := map[string]bool{}
	waiting := slices.Clone(formulas)

	for len(waiting) > settings.EmptyLength {
		current := opened(waiting[settings.FirstElement])
		waiting = waiting[singleTerm:]

		if seen[current.Text] {
			continue
		}

		seen[current.Text] = true
		parts := listParts(current.Text)
		found = append(found, naming.readComparison(parts, current.uses)...)

		for _, part := range parts {
			waiting = append(waiting, termWith(part, current.Sort, current.uses))
		}
	}

	return found
}

// readComparison reads a comparison in every way. Two numbers are equal when each is at most
// the other one, which z3 knows itself.
func (naming *namedSums) readComparison(parts []string, uses *definitions) []comparison {
	if len(parts) != comparisonLength {
		return nil
	}

	left, right := termWith(parts[comparedLeft], Float, uses), termWith(parts[comparedRight], Float, uses)

	switch head := parts[settings.FirstElement]; head {
	case floatLessOrEqual:
		return naming.ordered(apply(Boolean, head, left, right), left, right, settings.Zero)
	case floatLessThan:
		return naming.ordered(apply(Boolean, head, left, right), left, right, takenAway)
	case floatGreaterOrEqual:
		return naming.ordered(apply(Boolean, head, left, right), right, left, settings.Zero)
	case floatGreaterThan:
		return naming.ordered(apply(Boolean, head, left, right), right, left, takenAway)
	case floatEqual:
		// This is the question whether the other side is an integer (IsInteger).
		if isRounding(left) || isRounding(right) {
			return nil
		}

		return slices.Concat(
			naming.ordered(apply(Boolean, floatLessOrEqual, left, right), left, right, settings.Zero),
			naming.ordered(apply(Boolean, floatGreaterOrEqual, left, right), right, left, settings.Zero),
		)
	default:
		return nil
	}
}

func isRounding(current Term) bool {
	return strings.HasPrefix(current.Text, settings.OpenParenthesis+roundingHead)
}

// ordered are the ways to read a term that says smaller <= larger + difference, for integers.
func (naming *namedSums) ordered(said, smaller, larger Term, difference int64) []comparison {
	if difference == settings.Zero {
		naming.pairs = append(naming.pairs, orderedPair{smaller: smaller, larger: larger})
	} else {
		// smaller < larger is false when larger is at most smaller.
		naming.pairs = append(naming.pairs, orderedPair{smaller: larger, larger: smaller})
	}

	sums := combined(naming.read(smaller), naming.read(larger), takenAway)
	found := make([]comparison, len(sums))

	for index := range sums {
		found[index] = comparison{term: said, sum: sums[index], limit: difference - sums[index].constant}
	}

	return found
}

// comparisonFacts relate the comparisons that have the same parts: the one with the lower limit
// implies the other one, and the same limit says the same.
func comparisonFacts(compared []comparison) []Term {
	groups := map[string][]comparison{}

	for index := range compared {
		key := compared[index].sum.key()
		groups[key] = append(groups[key], compared[index])
	}

	facts := make([][]Term, settings.EmptyLength, len(groups))
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		facts = append(facts, factsOfGroup(groups[key]))
	}

	return slices.Concat(facts...)
}

// factsOfGroup are the facts about comparisons of the same parts.
func factsOfGroup(group []comparison) []Term {
	if !compareSums(group) {
		return nil
	}

	var facts []Term

	terms := map[string]bool{}

	for index := range group {
		terms[group[index].term.Text] = true
		facts = append(facts, group[index].plainFacts()...)
	}

	plain := slices.DeleteFunc(ofTwoNumbers(&group[settings.FirstElement].sum), func(current comparison) bool {
		return terms[current.term.Text]
	})
	related := slices.Concat(group, plain)
	slices.SortStableFunc(related, func(first, second comparison) int { return cmp.Compare(first.limit, second.limit) })

	return append(facts, relatedFacts(related)...)
}

func compareSums(compared []comparison) bool {
	return slices.ContainsFunc(compared, func(current comparison) bool { return current.ofSums() })
}

// plainFacts say what a comparison with sums is when at most one part is left of it.
func (current *comparison) plainFacts() []Term {
	if !current.ofSums() {
		return nil
	}

	var plain Term

	switch part := current.sum.only(); {
	case len(current.sum.names()) == settings.EmptyLength:
		plain = BooleanLiteral(current.limit >= settings.Zero)
	case part.count == added:
		plain = isAtMost(part.number, current.limit)
	case part.count == takenAway:
		plain = isAtLeast(part.number, -current.limit)
	default:
		return nil
	}

	return []Term{implies(And(current.sum.conditions()...), same(current.term, plain))}
}

// ofTwoNumbers are left <= right and left < right when the sum is left - right.
func ofTwoNumbers(sum *integerSum) []comparison {
	names := sum.names()
	if len(names) != opposites {
		return nil
	}

	left, right := sum.numbers[names[settings.FirstElement]], sum.numbers[names[singleTerm]]
	if sum.counts[left.Text] == takenAway {
		left, right = right, left
	}

	if sum.counts[left.Text] != added || sum.counts[right.Text] != takenAway {
		return nil
	}

	ofNumbers := integerSum{
		counts: sum.counts, numbers: sum.numbers, choices: nil,
		parts: []Term{IsSafeInteger(left), IsSafeInteger(right)}, sums: nil,
		constant: settings.Zero, literals: settings.Zero, size: opposites,
	}

	return []comparison{
		{term: apply(Boolean, floatLessOrEqual, left, right), sum: ofNumbers, limit: settings.Zero},
		{term: apply(Boolean, floatLessThan, left, right), sum: ofNumbers, limit: takenAway},
	}
}

// relatedFacts relate each comparison with those after it, which have the same or a higher limit.
func relatedFacts(group []comparison) []Term {
	var facts []Term

	for index := range group {
		after := group[index+singleTerm:]
		for other := range after[:min(len(after), settings.MaximumRelatedComparisons)] {
			facts = append(facts, group[index].relatedTo(&after[other])...)
		}
	}

	return facts
}

// relatedTo says that a comparison implies another one, or the same.
func (current *comparison) relatedTo(other *comparison) []Term {
	choices := slices.Concat(current.sum.choices, other.sum.choices)
	if current.term.Text == other.term.Text || contradict(choices) || !current.ofSums() && !other.ofSums() {
		return nil
	}

	relation := implies(current.term, other.term)
	if current.limit == other.limit {
		relation = same(current.term, other.term)
	}

	conditions := slices.Concat(current.sum.conditions(), other.sum.conditions())

	return []Term{implies(And(distinctTerms(conditions)...), relation)}
}

// distinctTerms are the terms without those that stand there before.
func distinctTerms(terms []Term) []Term {
	seen := map[string]bool{}

	return slices.DeleteFunc(slices.Clone(terms), func(current Term) bool {
		repeated := seen[current.Text]
		seen[current.Text] = true

		return repeated
	})
}
