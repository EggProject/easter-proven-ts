package smt

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// evidence proves what follows from the ranges of the numbers alone, so that z3 is not
// asked. The usual question about a loop is of this kind: a counter that is an integer
// between two limits is one after it was raised. z3 writes the addition of two doubles as a
// circuit of single bits and needs millions of steps for it.
//
// Everything here is an over-approximation: a range has every value that a term can have,
// and an outcome that is not excluded counts as possible. So a goal that follows here
// follows in z3, and what does not follow here is asked there.
type evidence struct {
	definitions map[string]string
	floats      map[string]bool
	parts       map[string][]string
	comparisons map[string]outcomes
	operations  map[string]rangeOperation
	// steps is how many parts of terms may still be looked at. It is a number of steps and
	// not a time, so the same question has the same answer everywhere.
	steps int
}

// truth is the value of a condition, as far as it is known.
type truth int

const (
	open truth = iota
	holds
	fails
)

func (known truth) negated() truth {
	if known == holds {
		return fails
	}

	if known == fails {
		return holds
	}

	return open
}

// outcomes are the possible results of the comparison of two doubles, one bit for each.
type outcomes uint

const (
	less outcomes = 1 << iota
	equal
	greater
	// unordered is the result when one of them is NaN.
	unordered

	noOutcome    outcomes = 0
	everyOutcome          = less | equal | greater | unordered
)

// flipped are the outcomes with the two numbers in the other order.
func (possible outcomes) flipped() outcomes {
	result := possible & (equal | unordered)
	if possible&less != noOutcome {
		result |= greater
	}

	if possible&greater != noOutcome {
		result |= less
	}

	return result
}

// within is the value of a condition that holds with some of the outcomes.
func (possible outcomes) within(holding outcomes) truth {
	switch {
	case possible&^holding == noOutcome:
		return holds
	case possible&holding == noOutcome:
		return fails
	default:
		return open
	}
}

// comparisonOutcomes are the results with which each comparison holds.
func comparisonOutcomes() map[string]outcomes {
	return map[string]outcomes{
		floatLessThan: less, floatLessOrEqual: less | equal, floatEqual: equal,
		floatGreaterThan: greater, floatGreaterOrEqual: greater | equal,
	}
}

// Evident reports for each goal whether it follows from the hypotheses of a query by the
// ranges of the numbers alone. The goal of the query itself is not asked.
func Evident(query *Query, goals []Term) []bool {
	search := newEvidence(query, goals)
	known := search.stated(query.Hypotheses)
	evident := make([]bool, len(goals))

	for index, goal := range goals {
		search.steps = settings.EvidentSteps
		evident[index] = search.proves(known, goal.Text, holds)
	}

	return evident
}

func newEvidence(query *Query, goals []Term) *evidence {
	search := &evidence{
		definitions: map[string]string{}, floats: map[string]bool{}, parts: map[string][]string{},
		comparisons: comparisonOutcomes(), operations: rangeOperations(), steps: settings.EvidentSteps,
	}

	for _, declaration := range query.Declarations {
		search.floats[declaration.Name] = declaration.Sort == Float
	}

	for _, stated := range slices.Concat(query.Hypotheses, goals) {
		search.define(stated.uses)
	}

	return search
}

// stated are the facts of the hypotheses.
func (search *evidence) stated(hypotheses []Term) *facts {
	known := newFacts(nil)

	for range settings.EvidentRounds {
		known.changed = false

		for _, hypothesis := range hypotheses {
			search.assume(known, hypothesis.Text, holds)
		}

		if known.impossible || !known.changed {
			break
		}
	}

	return known
}

func (search *evidence) define(uses *definitions) {
	if uses == nil {
		return
	}

	for _, used := range uses.all {
		if _, found := search.definitions[used.name]; !found {
			search.definitions[used.name] = used.content.Text
			search.define(used.content.uses)
		}
	}
}

// partsOf are the head and the arguments of a term. A constant has no arguments, and its
// head is "".
//
//nolint:gocritic // the sentence above says which result is which
func (search *evidence) partsOf(text string) (string, []string) {
	if content, found := search.definitions[text]; found {
		text = content
	}

	known, found := search.parts[text]
	if !found {
		known = listParts(text)
		search.parts[text] = known
	}

	if len(known) == settings.EmptyLength {
		return "", nil
	}

	return known[settings.FirstElement], known[settings.FirstElement+singleTerm:]
}

// isOver counts a step and reports whether there are none left.
func (search *evidence) isOver() bool {
	search.steps--

	return search.steps < settings.EmptyLength
}

// proves reports whether a condition has a value on every path that the facts allow.
func (search *evidence) proves(known *facts, text string, wanted truth) bool {
	if known.impossible || search.truthOf(known, text) == wanted {
		return true
	}

	head, arguments := search.partsOf(text)
	if search.isOver() {
		return false
	}

	switch head {
	case listNot:
		return search.proves(known, arguments[settings.FirstArgument], wanted.negated())
	case listAnd, listOr:
		if (head == listAnd) == (wanted == holds) {
			return search.provesEach(known, arguments, wanted)
		}

		return search.provesOne(known, arguments, wanted)
	case listChoice:
		return search.eachBranch(known, arguments, func(branch *facts, text string) bool {
			return search.proves(branch, text, wanted)
		})
	default:
		return false
	}
}

func (search *evidence) provesEach(known *facts, parts []string, wanted truth) bool {
	return !slices.ContainsFunc(parts, func(part string) bool { return !search.proves(known, part, wanted) })
}

// provesOne proves a value of one of the parts. While one is proven, those before it have
// the other value, because otherwise there is nothing left to prove.
func (search *evidence) provesOne(known *facts, parts []string, wanted truth) bool {
	known = newFacts(known)

	return slices.ContainsFunc(parts, func(part string) bool {
		if search.proves(known, part, wanted) {
			return true
		}

		search.assume(known, part, wanted.negated())

		return false
	})
}

// eachBranch asks about both branches of a choice, each with its condition.
func (search *evidence) eachBranch(
	known *facts, arguments []string, ask func(branch *facts, text string) bool,
) bool {
	for index, value := range []truth{holds, fails} {
		branch := newFacts(known)
		search.assume(branch, arguments[settings.FirstArgument], value)

		if !branch.impossible && !ask(branch, arguments[index+singleTerm]) {
			return false
		}
	}

	return true
}
