package analyze

import (
	"cmp"
	"maps"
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

	for index := range current.lists {
		candidates = append(candidates, prover.listCandidates(current, &current.lists[index])...)
	}

	candidates = append(candidates, guardCandidates(current)...)
	if prover.strong {
		candidates = append(candidates, strongerCandidates(current)...)
	}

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

// overState is a term in which the length of a text that a loop changes is
// calculated from the text, and what is read from a text that can be undefined
// is what it is when the text is present: only this mentions the state of the
// loop alone. The two can differ, and only what is proven of the result is used.
func (prover *prover) overState(current smt.Term, about *loop) smt.Term {
	current = prover.whilePresent(current)

	for _, length := range prover.lengths {
		if !length.isOlderThan(about) {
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
	defined := candidate{
		element: nil,
		term:    smt.Not(current.slots[binding.absent].state),
		text:    binding.name + " is defined",
	}

	if state.Sort == smt.Boolean {
		return []candidate{
			defined,
			{element: nil, term: state, text: binding.name},
			{element: nil, term: smt.Not(state), text: "!" + binding.name},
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
		element: nil, term: smt.ApplyPredicate(contract.Predicate, state),
		text: name + " is " + contract.Name + " (" + conditionOf(contract.Predicate.Format(), name) + ")",
	}}

	conjuncts := contract.Predicate.Conjuncts()
	if len(conjuncts) == singleArgument {
		return candidates
	}

	for _, conjunct := range conjuncts {
		candidates = append(candidates, candidate{
			element: nil, term: smt.ApplyPredicate(conjunct, state),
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
		candidates = append(candidates, candidate{element: nil, term: part, text: text})

		if relaxed, found := smt.Relax(part); found {
			candidates = append(
				candidates,
				candidate{element: nil, term: relaxed, text: text + " with < or > relaxed to <= or >="},
			)
		}
	}

	return candidates
}

// inferInvariants runs Houdini over the candidates of the loops of one loop statement, which
// stand in each other: it keeps the candidates that hold when their loop starts and that one
// iteration keeps true, and drops the others, until none is dropped. What is kept of one loop is
// known in the others, because a run comes to one after the other. The rest is an inductive
// invariant, assumed for the state of the loops. It is proven only for a loop that is
// reached: on a path that cannot be taken every candidate holds, also two that
// contradict each other, and with these everything would be proven.
func (prover *prover) inferInvariants(loops []*loop) {
	loops = slices.SortedFunc(slices.Values(loops), startedFirst)

	for _, current := range loops {
		current.candidates = prover.loopCandidates(current)
		current.kept = current.candidates
	}

	// What is kept of a loop is found again only when less is known of another one.
	waiting := slices.Clone(loops)
	for len(waiting) > settings.EmptyLength {
		current := waiting[settings.FirstElement]
		waiting = waiting[settings.FirstElement+singleArgument:]

		if kept := prover.keptBy(current, loops); len(kept) < len(current.kept) {
			current.kept = kept
			waiting = otherLoops(loops, current)
		}
	}

	for _, current := range loops {
		prover.assumeKept(current)
	}
}

func otherLoops(loops []*loop, current *loop) []*loop {
	return slices.DeleteFunc(slices.Clone(loops), func(other *loop) bool { return other == current })
}

// assumeKept makes the invariants of a loop known.
func (prover *prover) assumeKept(current *loop) {
	current.dropped = without(current.candidates, current.kept)

	if len(current.kept) > settings.EmptyLength {
		prover.assume(whenReached(current, candidateTerms(current.kept)),
			"loop invariant of the "+current.kind+" at "+current.location+": "+candidateTexts(current.kept))
	}

	prover.holdsForEvery(current)
}

// startedFirst compares two loops by the order in which the code comes to them.
func startedFirst(first, second *loop) int { return cmp.Compare(first.stateStart, second.stateStart) }

// keptBy are the candidates that hold when a loop starts and after every iteration, as far as
// those that are kept of the other loops show it. Those of a loop that started before are known
// at its start.
func (prover *prover) keptBy(current *loop, loops []*loop) []candidate {
	before := len(prover.hypotheses)
	defer func() { prover.hypotheses = prover.hypotheses[:before] }()

	known := prover.knownAtStart(current)

	for _, other := range otherLoops(loops, current) {
		facts := whenReached(other, candidateTerms(other.kept))
		if other.stateStart < current.stateStart {
			known = append(known, positionsBetween(len(prover.hypotheses), len(facts))...)
		}

		prover.hypotheses = append(prover.hypotheses, facts...)
	}

	kept, alive := prover.initiated(current, known), settings.EmptyLength
	for alive != len(kept) {
		alive = len(kept)
		kept = prover.consecutive(current, kept)
	}

	return kept
}

// whenReached says that facts hold when the path to a loop is taken. The path connects all of
// them, so they are one fact, which names the path once.
func whenReached(current *loop, facts []smt.Term) []smt.Term {
	if len(current.entryPath) == settings.EmptyLength || len(facts) == settings.EmptyLength {
		return facts
	}

	return []smt.Term{implies(smt.And(current.entryPath...), smt.And(facts...))}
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

// initiated are the kept candidates that hold for the state when the loop starts.
func (prover *prover) initiated(current *loop, known []int) []candidate {
	start := map[string]smt.Term{}
	for index := range current.slots {
		start[current.slots[index].state.Text] = current.slots[index].initial
	}

	return prover.holding(known, current.entryPath, current.kept, start)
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
// replacements. z3 checks the conjunction of the remaining candidates, and
// every candidate its counterexample makes false is dropped, until the
// conjunction is proven. When a counterexample makes none false, or z3
// answers unknown, each half of the remaining candidates is checked on its own,
// down to a single one: what is proven alone is never lost.
func (prover *prover) partHolding(part *independentPart, replacements map[string]smt.Term) []candidate {
	remaining := part.candidates
	for len(remaining) > settings.EmptyLength && !prover.hasGivenUp() {
		falsified, decided := prover.falsified(part.known, part.path, remaining, replacements)
		if !decided {
			return prover.halvesHolding(part, remaining, replacements)
		}

		if len(falsified) == settings.EmptyLength {
			return remaining
		}

		remaining = without(remaining, falsified)
	}

	return nil
}

// hasGivenUp reports whether the search for more candidates has met so many questions without an
// answer that it ends: the candidates that are still open are dropped.
func (prover *prover) hasGivenUp() bool {
	return prover.strong && prover.unanswered > settings.MaximumUndecidedCandidates
}

// halvesHolding checks each half of candidates that z3 does not decide together.
func (prover *prover) halvesHolding(
	part *independentPart, candidates []candidate, replacements map[string]smt.Term,
) []candidate {
	prover.unanswered++

	if len(candidates) == singleArgument {
		return nil
	}

	var holding []candidate

	for half := range slices.Chunk(candidates, (len(candidates)+singleArgument)/settings.Halves) {
		holding = append(holding, prover.partHolding(&independentPart{
			known: part.known, path: part.path, candidates: half,
		}, replacements)...)
	}

	return holding
}

// invariantLimit is the limit of the steps for a question about candidates. The search for more
// of them has the lower one: it asks again for the halves of what stays undecided.
func (prover *prover) invariantLimit() uint64 {
	if prover.strong {
		return settings.StrongerInvariantLimit
	}

	return settings.InvariantLimit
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
		limit: prover.invariantLimit(),
	})
	if solveError != nil || result.Status == smt.Unknown {
		return nil, false
	}

	dropped := falseIn(result.Model, candidates)

	return dropped, result.Status == smt.Proved || len(dropped) > settings.EmptyLength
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
	result, solveError := prover.decide(&question{
		replacements: nil, known: known, path: path, observe: nil, goal: goal, shown: goal,
		limit: settings.InvariantLimit,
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
