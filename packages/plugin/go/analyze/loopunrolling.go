package analyze

import (
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// unrolledCounterexample looks for a real run that breaks an obligation
// after up to settings.MaximumUnrolledIterations iterations of a loop: the state of
// the loop is the state after that many iterations executed from its start.
// It returns the counterexample, or "" after recording what it tried.
func (prover *prover) unrolledCounterexample(current *loop, obligation *obligation, tried *loopDecision) string {
	if current.unrollReason != "" {
		tried.unrolled = "bounded unrolling is not used: " + current.unrollReason

		return ""
	}

	left := settings.EmptyLength

	for iterations := range len(current.unrolled) + singleArgument {
		found, isLeft := prover.counterexampleAfter(current, obligation, iterations)
		if found != "" {
			return found
		}

		if isLeft {
			left++
		}
	}

	tried.unrolled = current.triedIterations(left)

	return ""
}

// questionWithout asks an obligation for a run that does not reach a loop, or is nil when
// every way to the obligation leads through the loop.
func (prover *prover) questionWithout(current *loop, obligation *obligation) *question {
	reached := len(current.entryPath)
	if len(obligation.path) >= reached && slices.Equal(obligation.path[:reached], current.entryPath) {
		return nil
	}

	asked := prover.questionOf(obligation)
	asked.path = appendTerm(obligation.path, smt.Not(smt.And(current.entryPath...)))

	return asked
}

// holdsWithout reports whether an obligation is proven for every run that does not reach a loop.
func (prover *prover) holdsWithout(current *loop, obligation *obligation) bool {
	asked := prover.questionWithout(current, obligation)
	if asked == nil {
		return true
	}

	result, solveError := prover.decide(asked)

	return solveError == nil && result.Status == smt.Proved
}

// loopCounterexample is the counterexample of a run that does not reach a loop, or else the
// one of a run that goes through it, or "".
func (prover *prover) loopCounterexample(current *loop, obligation *obligation, tried *loopDecision) string {
	if skipped := prover.skippedCounterexample(current, obligation); skipped != "" {
		return skipped
	}

	return prover.unrolledCounterexample(current, obligation, tried)
}

// skippedCounterexample is the counterexample of a run that does not reach a loop, or "".
func (prover *prover) skippedCounterexample(current *loop, obligation *obligation) string {
	asked := prover.questionWithout(current, obligation)
	if asked == nil || prover.dependsOnOther(current, asked) {
		return ""
	}

	found := prover.counterexampleOf(asked, obligation)
	if found == "" {
		return ""
	}

	return "without the " + current.kind + " at " + current.location + ": " + found
}

// counterexampleAfter is the counterexample after a number of iterations, or "", and
// whether this number is left out (triedIterations).
func (prover *prover) counterexampleAfter(current *loop, obligation *obligation, iterations int) (string, bool) {
	asked := prover.questionAfter(current, obligation, iterations)
	if prover.dependsOnOther(current, asked) {
		return "", true
	}

	found := prover.counterexampleOf(asked, obligation)
	if found == "" {
		return "", false
	}

	if current.guardAfterBody && !prover.isInBody(current, obligation) {
		// The iteration that ends at the condition has run, too.
		iterations++
	}

	return "after " + strconv.Itoa(iterations) + iterationsText(iterations) + " of the " + current.kind +
		" at " + current.location + ": " + found, false
}

// triedIterations says what the unrolling of a loop tried without a counterexample.
// Some numbers of iterations are left out, because their state depends on another
// loop.
func (current *loop) triedIterations(left int) string {
	const reason = "a value at the start of the loop comes from another loop"
	if left > len(current.unrolled) {
		return "bounded unrolling is not used: " + reason
	}

	tried := "unrolling up to " + strconv.Itoa(len(current.unrolled)) + iterationsText(len(current.unrolled)) +
		" from the start of the loop found no counterexample"
	if left == settings.EmptyLength {
		return tried
	}

	return tried + ", without " + strconv.Itoa(left) + " of the numbers of iterations: " + reason
}

// dependsOnOther reports whether a question about a loop from its start depends on
// the state of another loop, which the values at the start can bring in. Only the
// invariants limit that state, so a counterexample can have a value that no run
// reaches. The hypotheses are read as the question has them: one about the state
// of the loop is there about its state after the iterations.
func (prover *prover) dependsOnOther(current *loop, asked *question) bool {
	terms := append([]smt.Term{asked.goal, asked.shown}, asked.path...)

	return slices.ContainsFunc(prover.loopsBehind(terms, prover.hypothesesAt(asked.known, asked.replacements)),
		func(behind *loop) bool { return behind != current })
}

// iterationsText is " iteration" or " iterations".
func iterationsText(count int) string {
	if count == singleArgument {
		return " iteration"
	}

	return " iterations"
}

// stateAfter is the state of a loop after some iterations from its start,
// and the path to it.
func (current *loop) stateAfter(iterations int) unrolledIteration {
	if iterations > settings.EmptyLength {
		return current.unrolled[iterations-singleArgument]
	}

	initial := make([]smt.Term, settings.EmptyLength, len(current.slots))
	for index := range current.slots {
		initial = append(initial, current.slots[index].initial)
	}

	return unrolledIteration{path: current.entryPath, state: initial, observe: nil}
}

// questionAfter asks an obligation with the state of the loop after a number of
// iterations.
func (prover *prover) questionAfter(current *loop, obligation *obligation, iterations int) *question {
	after := current.stateAfter(iterations)
	state, path := after.state, after.path

	replacements := map[string]smt.Term{}
	for index := range current.slots {
		replacements[current.slots[index].state.Text] = state[index]
	}

	assumed := slices.Clone(path)
	for _, condition := range obligation.path {
		assumed = append(assumed, smt.Substitute(condition, replacements))
	}

	assumed = append(assumed, prover.iterationFacts(current, obligation, iterations)...)
	goal := smt.Substitute(obligation.goal, replacements)

	shown := obligation.term
	if !obligation.hidden {
		shown = smt.Substitute(obligation.term, replacements)
	}

	return &question{
		replacements: replacements, known: prover.allPositions(), path: assumed, goal: goal, shown: shown,
		observe: prover.unrolledObservations(current, obligation, iterations, shown, replacements),
		limit:   settings.UnrolledLimit,
	}
}

// counterexampleOf is the counterexample that z3 finds for a question about an
// obligation, or "".
func (prover *prover) counterexampleOf(asked *question, obligation *obligation) string {
	result, solveError := prover.decideWithAll(asked)
	if solveError != nil || result.Status != smt.Disproved {
		return ""
	}

	confirmed, model, confirmError := prover.confirmed(asked, prover.unknownValues(asked), result.Model)
	if confirmError != nil || !confirmed {
		return ""
	}

	return renderModel(model, obligation.shows)
}

// iterationFacts tie the length of an iterated array to the iterations: the
// loop ends after exactly that many, or for an obligation in the body runs
// at least one more.
func (prover *prover) iterationFacts(current *loop, obligation *obligation, iterations int) []smt.Term {
	if current.iterationLength == nil {
		return nil
	}

	count := smt.Number(float64(iterations))
	if !prover.isInBody(current, obligation) {
		return []smt.Term{smt.Compare("===", *current.iterationLength, count)}
	}

	return []smt.Term{smt.Compare(settings.GreaterThan, *current.iterationLength, count)}
}

// isInBody reports whether an obligation stands in the body of a loop.
func (prover *prover) isInBody(current *loop, obligation *obligation) bool {
	position := prover.obligationIndex(obligation)

	return position >= current.obligations.start && position < current.obligations.end
}

// obligationIndex is the position of an obligation in the list.
func (prover *prover) obligationIndex(current *obligation) int {
	for index := range prover.obligations {
		if &prover.obligations[index] == current {
			return index
		}
	}

	return len(prover.obligations)
}

// unrolledObservations are the values a counterexample of bounded unrolling
// shows: what was observed before the loop, what each unrolled iteration
// observed, the state after each iteration, and the value of the obligation.
func (prover *prover) unrolledObservations(
	current *loop,
	obligation *obligation,
	iterations int,
	shown smt.Term,
	replacements map[string]smt.Term,
) []smt.Observed {
	observed := slices.Clone(prover.observe[:current.observeStart])

	for index := range iterations {
		unrolled := current.unrolled[index]
		observed = append(observed, unrolled.observe...)

		for _, binding := range current.bindings {
			observed = append(observed, smt.Observed{
				Label: binding.name + " after iteration " + strconv.Itoa(index+singleArgument),
				Term:  unrolled.state[binding.value],
			})
		}
	}

	if !obligation.hidden {
		observed = append(observed, smt.Observed{Label: obligation.shows, Term: shown})
	}

	if obligation.absent != nil {
		observed = append(
			observed,
			smt.Observed{Label: absentLabel, Term: smt.Substitute(*obligation.absent, replacements)},
		)
	}

	return observed
}
