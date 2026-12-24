package analyze

import (
	"fmt"
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// question asks z3 whether hypotheses of the prover and a path prove a goal.
type question struct {
	// replacements are applied to the hypotheses.
	replacements map[string]smt.Term
	// known are the positions of the hypotheses.
	known   []int
	path    []smt.Term
	observe []smt.Observed
	goal    smt.Term
	// shown is the value a counterexample is about.
	shown smt.Term
}

// decide asks z3 without the definitions first, which cost it many steps. Only
// a counterexample that a definition can exclude needs them.
func (prover *prover) decide(asked *question) (smt.Result, error) {
	kept := prover.withoutDefinitions(asked.known)

	result, checkError := prover.check(asked, kept)
	if checkError != nil || result.Status != smt.Disproved || len(kept) == len(asked.known) ||
		!prover.dependsOnLengths(asked) {
		return result, checkError
	}

	return prover.check(asked, asked.known)
}

// withoutDefinitions are the positions of the hypotheses that are no definition.
func (prover *prover) withoutDefinitions(positions []int) []int {
	return slices.DeleteFunc(slices.Clone(positions), func(position int) bool { return prover.definitions[position] })
}

// cheapHypotheses are the hypotheses at some positions without the definitions.
func (prover *prover) cheapHypotheses(positions []int) []smt.Term {
	return prover.hypothesesAt(prover.withoutDefinitions(positions), nil)
}

// check asks z3 with the hypotheses at some positions.
func (prover *prover) check(asked *question, positions []int) (smt.Result, error) {
	result, checkError := prover.analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.hypothesesAt(positions, asked.replacements), asked.path),
		Goal:         asked.goal,
		Observe:      asked.observe,
	})
	if checkError != nil {
		return result, fmt.Errorf("asking the solver: %w", checkError)
	}

	return result, nil
}

// dependsOnLengths reports whether a question depends on the length of a text
// that has a definition.
func (prover *prover) dependsOnLengths(asked *question) bool {
	terms := append([]smt.Term{asked.goal, asked.shown}, asked.path...)
	connected := connectedConstants(terms, prover.hypothesesAt(asked.known, asked.replacements))

	return slices.ContainsFunc(prover.lengths, func(length *textLength) bool { return connected[length.number.Text] })
}

// hypothesesAt are the hypotheses at some positions after the replacements.
func (prover *prover) hypothesesAt(positions []int, replacements map[string]smt.Term) []smt.Term {
	terms := make([]smt.Term, settings.EmptyLength, len(positions))
	for _, position := range positions {
		hypothesis := prover.hypotheses[position]
		if len(replacements) > settings.EmptyLength {
			hypothesis = smt.Substitute(hypothesis, replacements)
		}

		terms = append(terms, hypothesis)
	}

	return terms
}

// allPositions are the positions of all hypotheses made so far.
func (prover *prover) allPositions() []int { return positionsBefore(len(prover.hypotheses)) }

// positionsBefore are the positions of the hypotheses before end.
func positionsBefore(end int) []int {
	positions := make([]int, end)
	for index := range positions {
		positions[index] = index
	}

	return positions
}
