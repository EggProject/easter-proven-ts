package analyze

import (
	"regexp"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A loop has as many iterations as its run needs, so the first prover of a function knows only
// what stays true in each of them. For an obligation that this does not decide, the function is
// run again, by a prover that writes the loops out (unrolledloops.go), or by one that looks for
// more that stays true (strongerinvariants.go).

// elementPosition is the position of an element in the part of a value.
var elementPosition = regexp.MustCompile(`\[\d+\]`)

// provenCode is code that can be run again: make gives a new prover of it.
type provenCode struct {
	prover func() *prover
	run    func(prover *prover)
}

// attempt is how the code is run again.
type attempt struct {
	// unrolling is the number of iterations of each loop that are written out.
	unrolling int
	// exactly is set when no loop ends before, unless its code says so.
	exactly bool
	// strong is set to look for more invariants.
	strong bool
}

// prove runs code, and decides its obligations. The runs of the same code ask many of the same
// questions, so z3 answers each of them once.
func (analyzer *Analyzer) prove(code provenCode) {
	solver := analyzer.solver
	analyzer.solver = solver.Remembering()

	defer func() { analyzer.solver = solver }()

	prover := code.prover()
	prover.code = &code
	code.run(prover)
	analyzer.finish(prover)
}

// attempted is the prover that has run the code again. Every obligation asks the same one.
func (prover *prover) attempted(how attempt) *prover {
	if before, found := prover.attempts[how]; found {
		return before
	}

	again := prover.code.prover()
	again.unrolling, again.exactly, again.strong = how.unrolling, how.exactly, how.strong
	again.hasSeveralLoops = len(prover.loops) > singleArgument
	prover.code.run(again)
	again.assumeAwaited()
	prover.attempts[how] = again

	return again
}

// repeatedObligation is an obligation of another run of the code that comes from the same place.
type repeatedObligation struct {
	*obligation

	// isWanted is set when a value that breaks it breaks the obligation that was asked for, and
	// not another condition of the same value.
	isWanted bool
}

// sameObligations are the obligations of another run that decide one of the first run: one for
// each iteration around it. The other run can know more about the value that is stored, such as
// the object in a variable, and have an obligation for each part of it, or for the whole.
func (prover *prover) sameObligations(wanted *obligation) []repeatedObligation {
	var same []repeatedObligation

	for index := range prover.obligations {
		current := &prover.obligations[index]
		if current.node == wanted.node && current.stored == wanted.stored && isPartOfOther(current.part, wanted.part) {
			same = append(same, repeatedObligation{
				obligation: current, isWanted: current.part != wanted.part || current.condition == wanted.condition,
			})
		}
	}

	return same
}

// isPartOfOther reports whether one of two parts of a value is in the other. An element at a
// place can be any element of another run.
func isPartOfOther(one, other string) bool {
	one, other = withoutPositions(one), withoutPositions(other)

	return strings.HasPrefix(one, other) || strings.HasPrefix(other, one)
}

// withoutPositions is the part of a value with any element in place of one at a position.
func withoutPositions(part string) string {
	return elementPosition.ReplaceAllString(part, anyElementPath)
}

// unrolledAnswer is what the run with the loops written out says about an obligation.
type unrolledAnswer struct {
	counterexample string
	doubt          string
	candidate      string
	isProven       bool
	isBroken       bool
	// isSettled is set when more iterations show nothing that these do not.
	isSettled bool
}

// doubted is what the message of an obligation says when a run that breaks it depends on values
// that are not known.
func doubted(unknown []opaqueValue) string {
	return "the proof depends on values the prover does not analyse: " + strings.Join(descriptions(unknown), ", ")
}

// askUnrolled looks for a run of the code that breaks an obligation, among those with no more
// than a number of iterations of each loop.
func (prover *prover) askUnrolled(wanted *obligation, loops []*loop, iterations int) unrolledAnswer {
	unrolled := prover.attempted(attempt{unrolling: iterations, exactly: false, strong: false})
	answer := unrolledAnswer{
		counterexample: "", doubt: "", candidate: "",
		isProven: true, isBroken: false, isSettled: unrolled.iterations == settings.MaximumRunIterations,
	}

	unrolled.askAll(wanted, loops, &answer)

	// What a run with more iterations adds is never one of the first ones.
	if answer.isBroken && answer.counterexample == "" && iterations == settings.FirstUnrolledIterations {
		answer.counterexample = prover.askExactly(wanted, loops)
	}

	isCut := unrolled.isCut()
	answer.isProven = answer.isProven && !isCut
	answer.isSettled = answer.isSettled || !isCut

	return answer
}

// askAll decides an obligation of the run in each place where the run has it, until one of them
// has a counterexample.
func (prover *prover) askAll(wanted *obligation, loops []*loop, answer *unrolledAnswer) {
	for _, current := range prover.sameObligations(wanted) {
		one := prover.askUnrolledObligation(current.obligation, loops)
		answer.isProven = answer.isProven && one.isProven
		answer.isSettled = answer.isSettled || !one.isProven

		// One that is not wanted only counts for a proof.
		if current.isWanted {
			answer.take(&one)
		}

		if answer.counterexample != "" {
			return
		}
	}
}

// take adds the counterexample of an obligation of the run, or why it is none.
func (answer *unrolledAnswer) take(one *obligationAnswer) {
	answer.counterexample = one.counterexample
	answer.isBroken = answer.isBroken || one.isBroken

	if one.doubt != "" {
		answer.doubt, answer.candidate = one.doubt, one.candidate
	}
}

// askExactly looks for a counterexample with one number of iterations after the other. Where the
// runs with fewer and with more iterations meet, a value that is not known in one of them makes
// the counterexample of another one doubtful, which says nothing about that value.
func (prover *prover) askExactly(wanted *obligation, loops []*loop) string {
	for iterations := range settings.FirstUnrolledIterations + singleArgument {
		exact := prover.attempted(attempt{unrolling: iterations, exactly: true, strong: false})

		for _, current := range exact.sameObligations(wanted) {
			if one := exact.askUnrolledObligation(current.obligation, loops); current.isWanted &&
				one.counterexample != "" {
				return one.counterexample
			}
		}
	}

	return ""
}

// obligationAnswer is what a run with the loops written out says about one of its obligations.
type obligationAnswer struct {
	// counterexample is "" when a part of it is not known: a value without an analysis, then
	// doubt says which one and candidate shows it, or the state of a loop that is not written out.
	counterexample string
	doubt          string
	candidate      string
	isProven       bool
	isBroken       bool
}

// askUnrolledObligation decides an obligation of a run with the loops written out.
func (prover *prover) askUnrolledObligation(current *obligation, loops []*loop) obligationAnswer {
	asked := prover.questionOf(current)
	asked.observe = observedFor(prover.observe[:current.observed], current)
	asked.limit = settings.UnrolledLimit

	result, solveError := prover.decide(asked)
	answer := obligationAnswer{
		counterexample: "", doubt: "", candidate: "",
		isProven: solveError == nil && result.Status == smt.Proved,
		isBroken: solveError == nil && result.Status == smt.Disproved,
	}

	if !answer.isBroken || len(prover.dependentLoops(current)) > settings.EmptyLength {
		return answer
	}

	unknown := prover.unknownValues(asked)

	isConfirmed, model, confirmError := prover.confirmed(asked, unknown, result.Model)
	if confirmError != nil {
		return answer
	}

	if !isConfirmed {
		shown := unmarked(result.Model)
		answer.doubt = doubted(unknown)
		answer.candidate = prover.iterationsOf(loops, shown.marks) + ": " + renderModel(shown.values, current.shows)

		return answer
	}

	shown := unmarked(prover.shortest(asked, current, unknown, model))
	answer.counterexample = prover.iterationsOf(loops, shown.marks) + ": " + renderModel(shown.values, current.shows)

	return answer
}

// shortest is the model of a counterexample with as few iterations as there can be.
func (prover *prover) shortest(
	asked *question, current *obligation, unknown []opaqueValue, model []smt.Value,
) []smt.Value {
	for iterations := range prover.unrolling {
		limits := prover.withFewer(iterations, current.observed)
		if len(limits) == settings.EmptyLength {
			break
		}

		shorter := *asked
		shorter.path = slices.Concat(asked.path, limits)

		if found, isReal := prover.realModel(&shorter, unknown); isReal {
			return found
		}
	}

	return model
}

// realModel is the model of a real counterexample of a question, or false when none is found.
func (prover *prover) realModel(asked *question, unknown []opaqueValue) ([]smt.Value, bool) {
	result, solveError := prover.decideWithAll(asked)
	if solveError != nil || result.Status != smt.Disproved {
		return nil, false
	}

	isReal, model, confirmError := prover.confirmed(asked, unknown, result.Model)

	return model, confirmError == nil && isReal
}

// isCut reports whether a run can need more iterations than were written out.
func (prover *prover) isCut() bool {
	if prover.cutKnown {
		return prover.cutPossible
	}

	prover.cutKnown = true

	for _, path := range prover.cut {
		unreachable := smt.BooleanLiteral(false)

		result, solveError := prover.decide(&question{
			replacements: nil, known: prover.allPositions(), path: path, observe: nil,
			goal: unreachable, shown: unreachable, limit: settings.UnrolledLimit,
		})
		if solveError != nil || result.Status != smt.Proved {
			prover.cutPossible = true

			return true
		}
	}

	return false
}

// holdsStronger reports whether an obligation is proven with more invariants.
func (prover *prover) holdsStronger(wanted *obligation) bool {
	strong := prover.attempted(attempt{unrolling: settings.EmptyLength, exactly: false, strong: true})

	for _, current := range strong.sameObligations(wanted) {
		result, solveError := strong.decide(strong.questionOf(current.obligation))
		if solveError != nil || result.Status != smt.Proved {
			return false
		}
	}

	return true
}
