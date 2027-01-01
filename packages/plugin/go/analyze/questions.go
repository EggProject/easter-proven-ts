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
	// limit is the most steps of z3 for a question of this kind.
	limit uint64
}

// decide asks z3 first with the hypotheses that the question depends on, and without
// the facts of the unrolled iterations. Those describe only what the iterations read,
// so a proof seldom needs them, and they are up to settings.MaximumUnrolledIterations
// copies of the facts of each loop. What proves the goal from a part of the hypotheses
// proves it from all of them. Only a proof counts: every other answer comes from the
// whole question, because what is left out can still show that no run gets here.
func (prover *prover) decide(asked *question) (smt.Result, error) {
	narrower := *asked
	narrower.known = prover.connectedTo(asked.terms(), prover.withoutUnrolled(asked.known), asked.replacements)
	// Without a counterexample there is nothing to observe.
	narrower.observe = nil

	if len(narrower.known) < len(asked.known) {
		result, checkError := prover.decideWithAll(&narrower)
		if checkError != nil || result.Status == smt.Proved {
			return result, checkError
		}
	}

	return prover.decideWithAll(asked)
}

// withoutFreeTexts are the positions of the hypotheses without those that tie a number to the
// length of a text, where neither the terms of a question nor another hypothesis mentions this
// text. Each number that a length can be is the length of some text, so these hypotheses exclude
// nothing, and without them z3 needs no theory of texts beside the one of the numbers.
func (prover *prover) withoutFreeTexts(positions []int, terms []smt.Term) []int {
	texts := prover.definedTexts()
	mentioned := map[string]bool{}

	for _, term := range terms {
		addConstants(mentioned, term)
	}

	for _, position := range positions {
		if texts[position] == "" {
			addConstants(mentioned, prover.hypotheses[position])
		}
	}

	return slices.DeleteFunc(slices.Clone(positions), func(position int) bool {
		text := texts[position]

		return text != "" && !mentioned[text]
	})
}

// definedTexts are the texts of the hypotheses that tie a number to the length of a text without a
// value, by the position of the hypothesis. The first fact of a length says what it is and mentions
// no text.
func (prover *prover) definedTexts() map[int]string {
	texts := map[int]string{}

	for _, length := range prover.lengths {
		if _, isConstant := constantIndex(length.text.Text); !isConstant {
			continue
		}

		for _, position := range length.facts[settings.SecondArgument:] {
			texts[position] = length.text.Text
		}
	}

	return texts
}

// connectedTo are those of the positions whose hypothesis, after the replacements, a
// constant connects with one of the terms, also through other hypotheses, or that has no
// constant.
func (prover *prover) connectedTo(terms []smt.Term, positions []int, replacements map[string]smt.Term) []int {
	hypotheses := prover.hypothesesAt(positions, replacements)
	constants := connectedConstants(terms, hypotheses)
	connected := make([]int, settings.EmptyLength, len(positions))

	for index, position := range positions {
		if isConnected(hypotheses[index], constants) {
			connected = append(connected, position)
		}
	}

	return connected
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
	known := prover.withoutFreeTexts(asked.known, asked.observedTerms())
	kept := prover.withoutDefinitions(known)

	result, checkError := prover.check(asked, kept)
	if checkError != nil || result.Status != smt.Disproved || len(kept) == len(known) ||
		!prover.dependsOnLengths(asked) {
		return result, checkError
	}

	return prover.check(asked, known)
}

// withoutDefinitions are the positions of the hypotheses that are no definition.
func (prover *prover) withoutDefinitions(positions []int) []int {
	return slices.DeleteFunc(slices.Clone(positions), func(position int) bool { return prover.definitions[position] })
}

// withoutPlaces are the positions of the hypotheses without those about the place that a search
// finds (noteFound). Only the ranges of the numbers get them.
func (prover *prover) withoutPlaces(positions []int) []int {
	if len(prover.noted.places) == settings.EmptyLength {
		return positions
	}

	return slices.DeleteFunc(slices.Clone(positions), func(position int) bool {
		return prover.noted.places[position] != nil
	})
}

// rangeQuery is what is asked of the ranges of the numbers, with the hypotheses at some positions
// and a path. It has no goal of its own.
func (prover *prover) rangeQuery(known []int, path []smt.Term) *smt.Query {
	return &smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.hypothesesAt(prover.withoutDefinitions(known), nil), path),
		Goal:         smt.BooleanLiteral(true),
		Observe:      nil,
	}
}

// check asks z3 with the hypotheses at some positions.
func (prover *prover) check(asked *question, positions []int) (smt.Result, error) {
	result, checkError := prover.analyzer.solver.WithLimit(asked.limit).Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses: slices.Concat(
			prover.hypothesesAt(prover.withoutPlaces(positions), asked.replacements), asked.path,
		),
		Goal:    asked.goal,
		Observe: asked.observe,
	})
	if checkError != nil {
		return result, fmt.Errorf("asking the solver: %w", checkError)
	}

	return result, nil
}

// follows reports whether hypotheses and a path prove a goal, for a question whose
// counterexample nobody reads. So z3 is not asked when a few chosen values are one.
func (prover *prover) follows(known []int, path []smt.Term, goal smt.Term) bool {
	known = prover.withoutPlaces(prover.withoutFreeTexts(known, append([]smt.Term{goal}, path...)))

	stated := smt.Query{
		Declarations: prover.declarations, Hypotheses: slices.Concat(prover.hypothesesAt(known, nil), path),
		Goal: goal, Observe: nil,
	}
	if smt.Refuted(&stated, []smt.Term{goal})[settings.FirstElement] {
		return false
	}

	result, solveError := prover.analyzer.solver.WithLimit(settings.DirectProofLimit).Check(&stated)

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

// observedTerms are the terms of a question, those whose values a counterexample states, and those
// that replace constants, with the replaced ones.
func (asked *question) observedTerms() []smt.Term {
	terms := asked.terms()

	for replaced, replacedModule := range asked.replacements {
		terms = append(terms, replacedModule, smt.Variable(replaced, replacedModule.Sort))
	}

	for index := range asked.observe {
		terms = append(terms, asked.observe[index].Term)
	}

	return terms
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
// counterexample that satisfies all of them. The error says that z3 gave no answer.
func (prover *prover) confirmed(
	asked *question, unknown []opaqueValue, model []smt.Value,
) (bool, []smt.Value, error) {
	if len(unknown) == settings.EmptyLength {
		return true, model, nil
	}

	witnesses := asked.witnesses(unknown)
	if len(witnesses) < len(unknown) {
		return false, nil, nil
	}

	witnessed := *asked
	witnessed.path = slices.Concat(witnesses, asked.path)
	result, solveError := prover.check(&witnessed, prover.withoutFreeTexts(asked.known, witnessed.observedTerms()))

	return solveError == nil && result.Status == smt.Disproved, result.Model, solveError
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
