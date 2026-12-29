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
	// limit is the resource limit, or 0 for the one of every question.
	limit uint64
}

// decide asks z3 without the facts of the unrolled iterations first. They
// describe only what those iterations read, so a proof seldom needs them, and
// they are up to settings.MaximumUnrolledIterations copies of the facts of each
// loop. Only a proof counts: every other answer comes from the whole question.
func (prover *prover) decide(asked *question) (smt.Result, error) {
	narrower := *asked
	narrower.known = prover.withoutUnrolled(asked.known)

	if len(narrower.known) < len(asked.known) {
		result, checkError := prover.decideWithAll(&narrower)
		if checkError != nil || result.Status == smt.Proved {
			return result, checkError
		}
	}

	return prover.decideWithAll(asked)
}

// withoutUnrolled are the positions of the hypotheses that no unrolled iteration
// made.
func (prover *prover) withoutUnrolled(positions []int) []int {
	return slices.DeleteFunc(slices.Clone(positions), func(position int) bool {
		return slices.ContainsFunc(prover.loops, func(current *loop) bool {
			return position >= current.unrolledHypotheses.start && position < current.unrolledHypotheses.end
		})
	})
}

// decideWithAll asks z3 without the definitions first, which cost it many steps. Only
// a counterexample that a definition can exclude needs them.
func (prover *prover) decideWithAll(asked *question) (smt.Result, error) {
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

// rangeQuery is what is asked of the ranges of the numbers, with the hypotheses at some positions
// and a path. It has no goal of its own.
func (prover *prover) rangeQuery(known []int, path []smt.Term) *smt.Query {
	return &smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.cheapHypotheses(known), path),
		Goal:         smt.BooleanLiteral(true),
		Observe:      nil,
		Limit:        settings.EmptyLength,
	}
}

// check asks z3 with the hypotheses at some positions.
func (prover *prover) check(asked *question, positions []int) (smt.Result, error) {
	result, checkError := prover.analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.hypothesesAt(positions, asked.replacements), asked.path),
		Goal:         asked.goal,
		Observe:      asked.observe,
		Limit:        asked.limit,
	})
	if checkError != nil {
		return result, fmt.Errorf("asking the solver: %w", checkError)
	}

	return result, nil
}

// follows reports whether hypotheses and a path prove a goal, for a question whose
// counterexample nobody reads. So z3 is not asked when a few chosen values are one.
func (prover *prover) follows(known []int, path []smt.Term, goal smt.Term) bool {
	stated := smt.Query{
		Declarations: prover.declarations, Hypotheses: slices.Concat(prover.hypothesesAt(known, nil), path),
		Goal: goal, Observe: nil, Limit: settings.EmptyLength,
	}
	if smt.Refuted(&stated, []smt.Term{goal})[settings.FirstElement] {
		return false
	}

	result, solveError := prover.analyzer.solver.Check(&stated)

	return solveError == nil && result.Status == smt.Proved
}

// dependsOnLengths reports whether a question depends on the length of a text
// that has a definition.
func (prover *prover) dependsOnLengths(asked *question) bool {
	connected := connectedConstants(asked.terms(), prover.hypothesesAt(asked.known, asked.replacements))

	return slices.ContainsFunc(prover.lengths, func(length *textLength) bool { return connected[length.number.Text] })
}

// terms are the goal, the shown value and the path of a question.
func (asked *question) terms() []smt.Term {
	return append([]smt.Term{asked.goal, asked.shown}, asked.path...)
}

// unknownValues are the values without an analysis a question depends on: those
// its terms mention, those a hypothesis relates to a constant it depends on, and
// those the witness of such a value mentions, repeated until nothing is added. A
// disproof can rely on any of them.
func (prover *prover) unknownValues(asked *question) []opaqueValue {
	terms, hypotheses := asked.terms(), prover.hypothesesAt(asked.known, asked.replacements)

	for {
		connected := connectedConstants(terms, hypotheses)
		unknown := slices.DeleteFunc(slices.Clone(prover.opaque), func(opaque opaqueValue) bool {
			return !connected[opaque.name]
		})

		further := append(asked.terms(), asked.witnesses(unknown)...)
		if len(further) == len(terms) {
			return unknown
		}

		terms = further
	}
}

// witnesses are the witnesses of the values that have one.
func (asked *question) witnesses(unknown []opaqueValue) []smt.Term {
	var witnesses []smt.Term

	for _, opaque := range unknown {
		if opaque.witness != nil {
			witnesses = append(witnesses, smt.Substitute(*opaque.witness, asked.replacements))
		}
	}

	return witnesses
}

// confirmed reports whether the counterexample of a question is real, and gives
// its model: always when the question depends on no value the prover does not
// analyse, and otherwise when every such value has a witness and z3 finds a
// counterexample that satisfies all of them.
func (prover *prover) confirmed(asked *question, unknown []opaqueValue, model []smt.Value) (bool, []smt.Value) {
	if len(unknown) == settings.EmptyLength {
		return true, model
	}

	witnesses := asked.witnesses(unknown)
	if len(witnesses) < len(unknown) {
		return false, nil
	}

	witnessed := *asked
	witnessed.path = slices.Concat(witnesses, asked.path)
	result, solveError := prover.check(&witnessed, asked.known)

	return solveError == nil && result.Status == smt.Disproved, result.Model
}

// hypothesesAt are the hypotheses at some positions after the replacements.
func (prover *prover) hypothesesAt(positions []int, replacements map[string]smt.Term) []smt.Term {
	terms := make([]smt.Term, settings.EmptyLength, len(positions))
	for _, position := range positions {
		terms = append(terms, prover.hypotheses[position])
	}

	if len(replacements) == settings.EmptyLength {
		return terms
	}

	return smt.SubstituteAll(terms, replacements)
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
