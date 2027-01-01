package smt

import (
	"math"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// facts are what is known on one path. The facts of a branch stand in front of those
// around it.
type facts struct {
	around *facts
	truths map[string]truth
	ranges map[string]numberRange
	// orders are the possible outcomes of a comparison, by its left and its right side.
	orders map[string]map[string]outcomes
	// answers are the results that were found out since the last change. A part of a term stands in
	// many places, and each place asks for it again.
	answers answers
	// version counts the changes.
	version int
	// impossible says that the facts exclude each other.
	impossible bool
	changed    bool
}

// answers are the results for terms, as long as the facts stay as they are.
type answers struct {
	truths   map[string]truth
	ranges   map[string]numberRange
	outcomes map[string]outcomes
	version  int
}

// change counts a change of the facts.
func (known *facts) change() {
	known.changed = true
	known.version++
}

// found are the results for the facts as they are now. A branch without a fact of its own has those
// of the facts around it.
func (known *facts) found() *answers {
	for known.version == settings.EmptyLength && known.around != nil {
		known = known.around
	}

	version := settings.EmptyLength
	for current := known; current != nil; current = current.around {
		version += current.version
	}

	if known.answers.truths == nil || known.answers.version != version {
		known.answers = answers{
			truths: map[string]truth{}, ranges: map[string]numberRange{}, outcomes: map[string]outcomes{},
			version: version,
		}
	}

	return &known.answers
}

func newFacts(around *facts) *facts {
	return &facts{
		around: around, truths: map[string]truth{}, ranges: map[string]numberRange{},
		orders:     map[string]map[string]outcomes{},
		impossible: around != nil && around.impossible, changed: false, version: settings.EmptyLength,
		answers: answers{truths: nil, ranges: nil, outcomes: nil, version: settings.EmptyLength},
	}
}

func (known *facts) truthOf(text string) truth {
	for current := known; current != nil; current = current.around {
		if value, found := current.truths[text]; found {
			return value
		}
	}

	return open
}

func (known *facts) rangeOf(text string) numberRange {
	for current := known; current != nil; current = current.around {
		if found, isKnown := current.ranges[text]; isKnown {
			return found
		}
	}

	return anyNumber()
}

func (known *facts) orderOf(left, right string) outcomes {
	for current := known; current != nil; current = current.around {
		if found, isKnown := current.orders[left][right]; isKnown {
			return found
		}
	}

	return everyOutcome
}

// narrow adds that a number lies in a range.
func (search *evidence) narrow(known *facts, text string, added numberRange) {
	text = search.chosen(known, text)
	before := search.rangeOf(known, text)

	after := before.met(added)
	if after == before {
		return
	}

	known.ranges[text] = after
	known.change()
	known.impossible = known.impossible || after.isEmpty()

	switch head, arguments := search.partsOf(text); head {
	case listChoice:
		search.narrowBranches(known, arguments, after)
	case floatNegate:
		search.narrow(known, arguments[settings.FirstArgument], after.negated())
	case floatMagnitude:
		search.narrow(known, arguments[settings.FirstArgument], after.joined(after.negated()))
	default:
	}
}

// narrowBranches decides the condition of a choice when one of its branches has no number
// of the range: a number that is missing is NaN, so a comparison that holds says that it is
// there.
func (search *evidence) narrowBranches(known *facts, arguments []string, added numberRange) {
	for index, value := range []truth{holds, fails} {
		if search.rangeOf(known, arguments[index+singleTerm]).met(added).isEmpty() {
			search.assume(known, arguments[settings.FirstArgument], value.negated())
		}
	}
}

// assume adds that a condition has a value.
func (search *evidence) assume(known *facts, text string, value truth) {
	if known.impossible || search.isOver() {
		return
	}

	known.keep(text, search.truthOf(known, text), value)

	if known.impossible {
		return
	}

	head, arguments := search.partsOf(text)

	switch head {
	case listNot:
		search.assume(known, arguments[settings.FirstArgument], value.negated())
	case listAnd, listOr:
		if (head == listAnd) == (value == holds) {
			search.assumeEach(known, arguments, value)
		} else {
			search.assumeLast(known, arguments, value)
		}
	case listChoice:
		search.assumeBranch(known, arguments, value)
	case listSame:
		search.assumeSame(known, arguments, value)
	default:
		search.assumeAboutNumber(known, head, arguments, value)
	}
}

// keep stores the value of a condition whose value was the one before.
func (known *facts) keep(text string, before, value truth) {
	switch before {
	case open:
		known.truths[text] = value
		known.change()
	case value:
	default:
		known.impossible = true
	}
}

func (search *evidence) assumeEach(known *facts, parts []string, value truth) {
	for _, part := range parts {
		search.assume(known, part, value)
	}
}

// assumeLast adds that one of the parts has a value, which is known when all others are
// known to have the other one.
func (search *evidence) assumeLast(known *facts, parts []string, value truth) {
	var left []string

	for _, part := range parts {
		if search.truthOf(known, part) != value.negated() {
			left = append(left, part)
		}
	}

	if len(left) <= singleTerm {
		search.assumeEach(known, left, value)
	}
}

// assumeBranch adds that a choice has a value, when its condition is known or one of its
// branches has the other value.
func (search *evidence) assumeBranch(known *facts, arguments []string, value truth) {
	condition := arguments[settings.FirstArgument]

	for index, chosen := range []truth{holds, fails} {
		branch := arguments[index+singleTerm]

		switch {
		case search.truthOf(known, condition) == chosen:
			search.assume(known, branch, value)
		case search.truthOf(known, branch) == value.negated():
			search.assume(known, condition, chosen.negated())
		default:
		}
	}
}

// assumeSame adds that two terms are the same, or for conditions that they differ.
func (search *evidence) assumeSame(known *facts, sides []string, value truth) {
	left, right := sides[settings.FirstArgument], sides[settings.SecondArgument]

	if value == holds && search.isFloat(left) && search.isFloat(right) {
		search.narrow(known, left, search.rangeOf(known, right))
		search.narrow(known, right, search.rangeOf(known, left))
	}

	first, second := search.truthOf(known, left), search.truthOf(known, right)
	if value == fails {
		first, second = first.negated(), second.negated()
	}

	if first != open {
		search.assume(known, right, first)
	} else if second != open {
		search.assume(known, left, second)
	}
}

// isFloat reports whether a term is surely a number.
func (search *evidence) isFloat(text string) bool {
	head, arguments := search.partsOf(text)

	switch head {
	case "":
		return search.floats[text]
	case listChoice:
		return search.isFloat(arguments[secondBranch])
	default:
		_, isComputed := search.operations[head]

		return isComputed
	}
}

// assumeAboutNumber adds what a condition says about numbers.
func (search *evidence) assumeAboutNumber(known *facts, head string, arguments []string, value truth) {
	if holding, isComparison := search.comparisons[head]; isComparison {
		if value == fails {
			holding = everyOutcome &^ holding
		}

		search.order(known, arguments[settings.FirstArgument], arguments[settings.SecondArgument], holding)

		return
	}

	if added, found := rangeWith(head, value); found {
		search.narrow(known, arguments[settings.FirstArgument], added)
	}
}

// rangeWith is the range of the numbers for which a condition about one number has a value.
func rangeWith(head string, value truth) (numberRange, bool) {
	result := anyNumber()

	switch head {
	case floatIsNaN:
		if value == holds {
			return onlyNaN(), true
		}

		result.mayBeNaN = false
	case floatIsInfinite:
		if value == fails {
			result.low, result.high = -math.MaxFloat64, math.MaxFloat64
		}
	case floatIsNegative:
		if value == holds {
			result.high, result.mayBeNaN = settings.Zero, false
		} else {
			result.low = settings.Zero
		}
	default:
		return result, false
	}

	return result, true
}

// order adds the possible outcomes of a comparison, and what they say about both ranges.
func (search *evidence) order(known *facts, left, right string, possible outcomes) {
	left, right = search.chosen(known, left), search.chosen(known, right)
	before := search.compare(known, left, right)

	possible &= before
	if possible == noOutcome {
		known.impossible = true

		return
	}

	if possible != before {
		known.keepOrder(left, right, possible)
		known.keepOrder(right, left, possible.flipped())
		known.change()
	}

	search.orderSum(known, left)
	search.orderSum(known, right)

	first, second := search.rangeOf(known, left), search.rangeOf(known, right)
	search.narrow(known, left, second.reached(possible))
	search.narrow(known, right, first.reached(possible.flipped()))
}
