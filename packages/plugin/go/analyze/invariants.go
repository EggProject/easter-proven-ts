package analyze

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// constantIndex is the position of a constant in the declarations, read from
// its name, or false for any other symbol.
func constantIndex(symbol string) (int, bool) {
	digits, found := strings.CutPrefix(symbol, settings.ConstantNamePrefix)
	if !found {
		return settings.EmptyLength, false
	}

	index, parseError := strconv.Atoi(digits)

	return index, parseError == nil
}

// mentionsOnly reports whether every constant a term mentions was declared
// before position end.
func mentionsOnly(current smt.Term, end int) bool {
	for _, symbol := range smt.Symbols(current) {
		if index, constant := constantIndex(symbol); constant && index >= end {
			return false
		}
	}

	return true
}

// loopCandidates are the predicates an invariant is searched among, in a
// fixed order: for every carried number or string, each library condition
// of its type and each part of it joined by &&; for every carried boolean,
// itself and its negation; that every carried binding is defined; and each
// part of the loop condition, also with < and > relaxed to <= and >=. Only
// predicates over the state and the values from before the loop are kept.
func (prover *prover) loopCandidates(current *loop) []candidate {
	candidates := make([]candidate, settings.EmptyLength, len(current.bindings))
	for _, binding := range current.bindings {
		candidates = append(candidates, prover.bindingCandidates(current, binding)...)
	}

	candidates = append(candidates, guardCandidates(current)...)
	candidates = append(candidates, prover.endCandidates(current)...)

	seen := map[string]bool{}
	kept := make([]candidate, settings.EmptyLength, len(candidates))

	for index := range candidates {
		found := &candidates[index]
		found.term = prover.overState(found.term, current)

		if !seen[found.term.Text] && !isTrivial(found.term) && prover.isAboutState(found.term, current) {
			seen[found.term.Text] = true
			kept = append(kept, *found)
		}
	}

	return kept
}

// endCandidates are the smallest and the largest number that a variable can be when the loop starts,
// for the variables that a round gives the result of a division. The end of a search that halves
// stays below such a number, and only small integers are added without rounding.
func (prover *prover) endCandidates(current *loop) []candidate {
	var candidates []candidate

	atStart := prover.startQuery(current)

	for _, binding := range current.bindings {
		slot := current.slots[binding.value]
		if slot.state.Sort != smt.Float || !smt.Divides(slot.next) {
			continue
		}

		ends := smt.EndsOf(atStart, slot.initial)
		candidates = append(candidates, candidatesBetween(binding.name, slot.state, ends)...)
	}

	return candidates
}

// candidatesBetween say that a variable stays between the ends of its value in front of a loop.
func candidatesBetween(name string, state smt.Term, ends smt.Ends) []candidate {
	var candidates []candidate

	if !math.IsInf(ends.Low, settings.EitherSign) {
		candidates = append(candidates, candidate{
			term: smt.Compare(settings.GreaterOrEqual, state, smt.Number(ends.Low)),
			text: name + " >= " + formatNumber(ends.Low) + " (its smallest value in front of the loop)",
		})
	}

	if !math.IsInf(ends.High, settings.EitherSign) {
		candidates = append(candidates, candidate{
			term: smt.Compare(settings.LessOrEqual, state, smt.Number(ends.High)),
			text: name + " <= " + formatNumber(ends.High) + " (its largest value in front of the loop)",
		})
	}

	return candidates
}

func formatNumber(number float64) string {
	const everyDigit = -1

	return strconv.FormatFloat(number, 'f', everyDigit, settings.DoubleBits)
}

// startQuery has what is known when a loop starts.
func (prover *prover) startQuery(current *loop) *smt.Query {
	return prover.rangeQuery(prover.knownAtStart(current), current.entryPath)
}

// overState is a term in which the length of a text that a loop changes is
// calculated from the text, and what is read from a text that can be undefined
// is what it is when the text is present: only this mentions the state of the
// loop alone. The two can differ, and only what is proven of the result is used.
func (prover *prover) overState(current smt.Term, about *loop) smt.Term {
	return prover.withLengths(current, func(length *textLength) bool { return !length.isOlderThan(about) })
}

// overRound is overState for the proof that a loop ends, which also uses what is known about
// one round. A text that the round reads and that the loop does not carry, such as item.name
// in for (const item of items), keeps the number of its length: every fact about the length
// is about this number, and none is about the calculation, which costs z3 far more. What the
// loop carries is read once for all terms that the result is asked for.
func (prover *prover) overRound(about *loop) func(current smt.Term) smt.Term {
	carried := maps.Clone(about.stateNames)
	if carried == nil {
		carried = map[string]bool{}
	}

	for index := range about.slots {
		slot := &about.slots[index]
		addConstants(carried, slot.state)
		addConstants(carried, slot.next)
	}

	return func(current smt.Term) smt.Term {
		return prover.withLengths(current, func(length *textLength) bool {
			return !length.isOlderThan(about) && mentionsAny(length.text, carried)
		})
	}
}

// withLengths is a term in which the length of each text that isCalculated names is
// calculated from the text.
func (prover *prover) withLengths(current smt.Term, isCalculated func(length *textLength) bool) smt.Term {
	current = prover.whilePresent(current)

	for _, length := range prover.lengths {
		if isCalculated(length) {
			current = smt.WithLength(current, length.number, length.text, slices.Sorted(maps.Keys(length.thresholds)))
		}
	}

	return current
}

// isTrivial reports whether a candidate is true by its text alone.
func isTrivial(current smt.Term) bool {
	return current.Text == settings.TrueText || current.Text == "(not false)"
}

// binderPattern matches the binder of a contract condition.
var binderPattern = regexp.MustCompile(`\bvalue\b`)

// conditionOf renders a contract condition for a binding: the binder value
// becomes the name of the binding.
func conditionOf(condition, name string) string {
	return binderPattern.ReplaceAllLiteralString(condition, name)
}

// bindingCandidates are the candidates about one carried binding.
func (prover *prover) bindingCandidates(current *loop, binding loopBinding) []candidate {
	state := current.slots[binding.value].state
	defined := candidate{term: smt.Not(current.slots[binding.absent].state), text: binding.name + " is defined"}

	if state.Sort == smt.Boolean {
		return []candidate{
			defined,
			{term: state, text: binding.name},
			{term: smt.Not(state), text: "!" + binding.name},
		}
	}

	candidates := []candidate{defined}

	for _, contract := range prover.analyzer.libraryContracts() {
		if sortOfPrimitive(contract.Primitive) == state.Sort {
			candidates = append(candidates, contractCandidates(contract, state, binding.name)...)
		}
	}

	return candidates
}

// contractCandidates are a library condition for a binding and each part of
// it joined by &&.
func contractCandidates(contract *Contract, state smt.Term, name string) []candidate {
	candidates := []candidate{{
		term: smt.ApplyPredicate(contract.Predicate, state),
		text: name + " is " + contract.Name + " (" + conditionOf(contract.Predicate.Format(), name) + ")",
	}}

	conjuncts := contract.Predicate.Conjuncts()
	if len(conjuncts) == singleArgument {
		return candidates
	}

	for _, conjunct := range conjuncts {
		candidates = append(candidates, candidate{
			term: smt.ApplyPredicate(conjunct, state),
			text: conditionOf(conjunct.Format(), name) + " (part of " + contract.Name + ")",
		})
	}

	return candidates
}

// guardCandidates are the parts of the loop condition, and the strict
// comparisons among them relaxed.
func guardCandidates(current *loop) []candidate {
	if current.guard == nil {
		return nil
	}

	var candidates []candidate

	for index, part := range smt.Conjuncts(*current.guard) {
		text := "part " + strconv.Itoa(index+singleArgument) + " of the loop condition " + current.guardText
		candidates = append(candidates, candidate{term: part, text: text})

		if relaxed, found := smt.Relax(part); found {
			candidates = append(candidates, candidate{term: relaxed, text: text + " with < or > relaxed to <= or >="})
		}
	}

	return candidates
}

// inferInvariant runs Houdini over the candidates: it keeps those that hold
// when the loop starts, then drops every candidate the others do not keep
// true across one iteration, until none is dropped. The rest is an inductive
// invariant, assumed for the state of the loop. It is proven only for a loop that is
// reached: on a path that cannot be taken every candidate holds, also two that
// contradict each other, and with these everything would be proven.
func (prover *prover) inferInvariant(current *loop) {
	current.candidates = prover.loopCandidates(current)

	alive := prover.initiated(current, current.candidates)
	for {
		next := prover.consecutive(current, alive)
		if len(next) == len(alive) {
			break
		}

		alive = next
	}

	current.kept, current.dropped = alive, without(current.candidates, alive)

	if len(alive) > settings.EmptyLength {
		prover.assume(whenReached(current, candidateTerms(alive)),
			"loop invariant of the "+current.kind+" at "+current.location+": "+candidateTexts(alive))
	}
}

// whenReached says that facts hold when the path to a loop is taken.
func whenReached(current *loop, facts []smt.Term) []smt.Term {
	if len(current.entryPath) == settings.EmptyLength {
		return facts
	}

	reached := make([]smt.Term, len(facts))
	for index, fact := range facts {
		reached[index] = implies(smt.And(current.entryPath...), fact)
	}

	return reached
}

// without are the candidates of all that are not in removed, in order.
func without(all, removed []candidate) []candidate {
	gone := map[string]bool{}
	for index := range removed {
		gone[removed[index].term.Text] = true
	}

	var rest []candidate

	for index := range all {
		if !gone[all[index].term.Text] {
			rest = append(rest, all[index])
		}
	}

	return rest
}

// initiated are the candidates that hold for the state when the loop starts.
func (prover *prover) initiated(current *loop, candidates []candidate) []candidate {
	return prover.initiatedBehind(
		current, candidates, &roundKnowledge{known: prover.knownAtStart(current), path: current.entryPath}, nil,
	)
}

// knownAtStart are the positions of the hypotheses that hold when a loop starts:
// those made before it, and the facts about the length of a text from before the
// loop that the loop is the first to read.
func (prover *prover) knownAtStart(current *loop) []int {
	known := positionsBefore(current.hypothesesBefore)

	for _, length := range prover.lengths {
		if length.isOlderThan(current) {
			known = append(known, length.facts...)
		}
	}

	slices.Sort(known)

	return slices.Compact(known)
}

// isAboutState reports whether a term mentions only the state of a loop and
// values from before the loop, also the length of a text from before it that the
// loop is the first to read.
func (prover *prover) isAboutState(current smt.Term, about *loop) bool {
	older := map[string]smt.Term{}

	for _, length := range prover.lengths {
		if length.isOlderThan(about) {
			older[length.number.Text] = smt.Number(settings.Zero)
		}
	}

	return mentionsOnly(smt.Substitute(current, older), about.stateEnd)
}

// partHolding are the candidates of an independent part that hold after the
// replacements. Those that follow from the ranges of the numbers alone hold, and
// those for which a few chosen values are a counterexample do not. z3 checks the
// conjunction of the others, and every candidate its counterexample makes false is
// dropped, until the conjunction is proven. When a counterexample makes none false,
// or z3 answers unknown, each remaining candidate is checked alone, unless there is
// only one.
func (prover *prover) partHolding(part *independentPart, replacements map[string]smt.Term) []candidate {
	if prover.asksRanges {
		return prover.evidentInCases(part, replacements)
	}

	judged := prover.quicklyJudged(part, replacements)
	proven := prover.provenTogether(part, judged.others, replacements)

	return without(part.candidates, without(part.candidates, slices.Concat(judged.chosen, proven)))
}

// provenTogether are the candidates that z3 proves.
func (prover *prover) provenTogether(
	part *independentPart, remaining []candidate, replacements map[string]smt.Term,
) []candidate {
	for len(remaining) > settings.EmptyLength {
		falsified, decided := prover.falsified(part.known, part.path, remaining, replacements)

		switch {
		case !decided && len(remaining) == singleArgument:
			return nil
		case !decided:
			return prover.eachHolding(part.known, part.path, remaining, replacements)
		case len(falsified) == settings.EmptyLength:
			return remaining
		default:
			remaining = without(remaining, falsified)
		}
	}

	return nil
}

// evidentInCases are the candidates that the ranges of the numbers show in each case of the
// conditions that they rest on.
func (prover *prover) evidentInCases(part *independentPart, replacements map[string]smt.Term) []candidate {
	stated := prover.rangeQuery(part.known, part.path)

	terms := substituted(part.candidates, replacements)
	judged := divided(part.candidates, smt.Evident(stated, terms)).withCases(stated, replacements)

	return without(part.candidates, without(part.candidates, judged.chosen))
}

// quicklyJudged chooses the candidates of a part that hold without a question to z3. The
// others are those that z3 has to decide.
func (prover *prover) quicklyJudged(part *independentPart, replacements map[string]smt.Term) dividedCandidates {
	stated := prover.rangeQuery(part.known, part.path)

	judged := divided(part.candidates, smt.Evident(stated, substituted(part.candidates, replacements)))
	if len(judged.others) == settings.EmptyLength {
		return judged
	}

	// A counterexample has to satisfy the definitions, too.
	whole := *stated
	known := prover.withoutFreeTexts(
		part.known, slices.Concat(substituted(judged.others, replacements), part.path),
	)
	whole.Hypotheses = slices.Concat(prover.hypothesesAt(known, nil), part.path)
	judged.others = divided(judged.others, smt.Refuted(&whole, substituted(judged.others, replacements))).others

	return judged.withCases(stated, replacements)
}

// substituted are the terms of candidates after the replacements.
func substituted(candidates []candidate, replacements map[string]smt.Term) []smt.Term {
	return smt.SubstituteAll(candidateTerms(candidates), replacements)
}

// dividedCandidates are the candidates that are chosen, and the others.
type dividedCandidates struct {
	chosen, others []candidate
}

// withCases also chooses the others that hold in each case of the conditions that they rest on.
func (judged dividedCandidates) withCases(stated *smt.Query, replacements map[string]smt.Term) dividedCandidates {
	inCases := make([]bool, len(judged.others))
	for index := range judged.others {
		inCases[index] = smt.EvidentInCases(stated, smt.Substitute(judged.others[index].term, replacements))
	}

	further := divided(judged.others, inCases)

	return dividedCandidates{chosen: slices.Concat(judged.chosen, further.chosen), others: further.others}
}

func divided(candidates []candidate, isChosen []bool) dividedCandidates {
	result := dividedCandidates{chosen: nil, others: nil}

	for index := range candidates {
		if isChosen[index] {
			result.chosen = append(result.chosen, candidates[index])
		} else {
			result.others = append(result.others, candidates[index])
		}
	}

	return result
}

// falsified asks z3 for the conjunction of the candidates and returns the
// candidates its counterexample makes false: none when the conjunction is
// proven. It reports false when z3 decides nothing that drops a candidate.
func (prover *prover) falsified(
	known []int,
	path []smt.Term,
	candidates []candidate,
	replacements map[string]smt.Term,
) ([]candidate, bool) {
	goals := make([]smt.Term, settings.EmptyLength, len(candidates))
	observed := make([]smt.Observed, settings.EmptyLength, len(candidates))

	for index := range candidates {
		goal := smt.Substitute(candidates[index].term, replacements)
		goals = append(goals, goal)
		observed = append(observed, smt.Observed{Label: strconv.Itoa(index), Term: goal})
	}

	goal := smt.And(goals...)

	result, solveError := prover.decide(&question{
		replacements: nil, known: known, path: path, observe: observed, goal: goal, shown: goal,
		limit: prover.candidateLimit(goal),
	})
	if solveError != nil || result.Status == smt.Unknown {
		return nil, false
	}

	dropped := falseIn(result.Model, candidates)

	return dropped, result.Status == smt.Proved || len(dropped) > settings.EmptyLength
}

// candidateLimit is the resource limit for a candidate, or 0 for the one of every question.
func (prover *prover) candidateLimit(goal smt.Term) uint64 {
	if prover.asksMeasures || smt.Divides(goal) || smt.MeasuresJoinedText(goal) {
		return settings.DividedResourceLimit
	}

	return settings.EmptyLength
}

// falseIn are the candidates a counterexample shows false: the observed
// value labelled with the position of each candidate.
func falseIn(model []smt.Value, candidates []candidate) []candidate {
	var dropped []candidate

	for _, shown := range model {
		index, parseError := strconv.Atoi(shown.Label)
		if parseError == nil && shown.Text == settings.FalseText {
			dropped = append(dropped, candidates[index])
		}
	}

	return dropped
}

// eachHolding checks each candidate alone.
func (prover *prover) eachHolding(
	known []int,
	path []smt.Term,
	candidates []candidate,
	replacements map[string]smt.Term,
) []candidate {
	var holding []candidate

	for index := range candidates {
		goal := smt.Substitute(candidates[index].term, replacements)
		if prover.provesWithin(prover.candidateLimit(goal), known, path, goal) {
			holding = append(holding, candidates[index])
		}
	}

	return holding
}

// consecutive are the candidates that hold at the end of the body when all
// of alive hold at its start.
func (prover *prover) consecutive(current *loop, alive []candidate) []candidate {
	end := map[string]smt.Term{}
	for index := range current.slots {
		end[current.slots[index].state.Text] = current.slots[index].next
	}

	return prover.holding(
		prover.allPositions(), slices.Concat(current.endPath, candidateTerms(alive)), alive, end,
	)
}

// proves reports whether z3 proves goal from the hypotheses at the known
// positions and a path.
func (prover *prover) proves(known []int, path []smt.Term, goal smt.Term) bool {
	return prover.provesWithin(settings.EmptyLength, known, path, goal)
}

// provesWithin is proves with a resource limit, or with the one of every question for 0.
func (prover *prover) provesWithin(limit uint64, known []int, path []smt.Term, goal smt.Term) bool {
	result, solveError := prover.decide(&question{
		replacements: nil, known: known, path: path, observe: nil, goal: goal, shown: goal,
		limit: limit,
	})

	return solveError == nil && result.Status == smt.Proved
}

func candidateTerms(candidates []candidate) []smt.Term {
	terms := make([]smt.Term, settings.EmptyLength, len(candidates))
	for index := range candidates {
		terms = append(terms, candidates[index].term)
	}

	return terms
}

func candidateTexts(candidates []candidate) string {
	texts := make([]string, settings.EmptyLength, len(candidates))
	for index := range candidates {
		texts = append(texts, candidates[index].text)
	}

	return strings.Join(texts, ", ")
}
