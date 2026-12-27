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
		asked := prover.questionAfter(current, obligation, iterations)
		if prover.dependsOnOther(current, asked) {
			left++

			continue
		}

		if found := prover.counterexampleOf(asked, obligation); found != "" {
			return "after " + strconv.Itoa(iterations) + iterationsText(iterations) + " of the " + current.kind +
				" at " + current.location + ": " + found
		}
	}

	tried.unrolled = current.triedIterations(left)

	return ""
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
// reaches.
func (prover *prover) dependsOnOther(current *loop, asked *question) bool {
	return slices.ContainsFunc(prover.loopsBehind(append([]smt.Term{asked.goal, asked.shown}, asked.path...)),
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
	}
}

// counterexampleOf is the counterexample that z3 finds for a question about an
// obligation, or "".
func (prover *prover) counterexampleOf(asked *question, obligation *obligation) string {
	result, solveError := prover.decideWithAll(asked)
	if solveError != nil || result.Status != smt.Disproved {
		return ""
	}

	confirmed, model := prover.confirmed(asked, prover.unknownValues(asked), result.Model)
	if !confirmed {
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
	position := prover.obligationIndex(obligation)

	if position >= current.obligations.start && position < current.obligations.end {
		return []smt.Term{smt.Compare(settings.GreaterThan, *current.iterationLength, count)}
	}

	return []smt.Term{smt.Compare("===", *current.iterationLength, count)}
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
