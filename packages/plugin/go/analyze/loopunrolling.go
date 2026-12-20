package analyze

import (
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// unrolledCounterexample looks for a real run that breaks an obligation
// after up to maximumUnrolledIterations iterations of a loop: the state of
// the loop is the state after that many iterations executed from its start.
// It returns the counterexample, or "" after recording what it tried.
func (prover *prover) unrolledCounterexample(current *loop, obligation *obligation, tried *loopDecision) string {
	if current.unrollReason != "" {
		tried.unrolled = "bounded unrolling is not used: " + current.unrollReason

		return ""
	}

	for iterations := range len(current.unrolled) + singleArgument {
		if found := prover.counterexampleAfter(current, obligation, iterations); found != "" {
			return found
		}
	}

	tried.unrolled = "unrolling up to " + strconv.Itoa(len(current.unrolled)) + iterationsText(len(current.unrolled)) +
		" from the start of the loop found no counterexample"

	return ""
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
	if iterations > emptyLength {
		return current.unrolled[iterations-singleArgument]
	}

	initial := make([]smt.Term, emptyLength, len(current.slots))
	for index := range current.slots {
		initial = append(initial, current.slots[index].initial)
	}

	return unrolledIteration{path: current.entryPath, state: initial, observe: nil}
}

// counterexampleAfter checks an obligation with the state of the loop after
// a number of iterations, and returns the counterexample it finds, or "".
func (prover *prover) counterexampleAfter(current *loop, obligation *obligation, iterations int) string {
	after := current.stateAfter(iterations)
	state, path := after.state, after.path

	replacements := map[string]smt.Term{}
	for index := range current.slots {
		replacements[current.slots[index].state.Text] = state[index]
	}

	substituted := func(terms []smt.Term) []smt.Term {
		result := make([]smt.Term, emptyLength, len(terms))
		for _, term := range terms {
			result = append(result, smt.Substitute(term, replacements))
		}

		return result
	}

	goal := smt.Substitute(obligation.goal, replacements)
	obligationPath := substituted(obligation.path)
	hypotheses := slices.Concat(substituted(prover.hypotheses), path, obligationPath,
		prover.iterationFacts(current, obligation, iterations))

	shown := obligation.term
	if !obligation.hidden {
		shown = smt.Substitute(obligation.term, replacements)
	}

	result, solveError := prover.analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations, Hypotheses: hypotheses, Goal: goal,
		Observe: prover.unrolledObservations(current, obligation, iterations, shown, replacements),
	})
	if solveError != nil || result.Status != smt.Disproved {
		return ""
	}

	if len(prover.opaqueIn(slices.Concat([]smt.Term{goal, shown}, obligationPath, path))) > emptyLength {
		return ""
	}

	return "after " + strconv.Itoa(iterations) + iterationsText(iterations) + " of the " + current.kind + " at " +
		current.location + ": " + renderModel(result.Model, obligation.shows)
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
		return []smt.Term{smt.Compare(">", *current.iterationLength, count)}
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

// opaqueIn describes the unanalysed values terms mention.
func (prover *prover) opaqueIn(terms []smt.Term) []string {
	var unknown []string

	for _, opaque := range prover.opaque {
		if slices.ContainsFunc(terms, func(term smt.Term) bool { return mentions(term, opaque.name) }) {
			unknown = append(unknown, opaque.what)
		}
	}

	return unknown
}
