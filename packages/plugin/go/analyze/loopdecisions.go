package analyze

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// dependentLoops are the loops whose state an obligation depends on: its
// goal, value or path mentions a constant of their state, directly or
// through the hypotheses about the constants it mentions.
func (prover *prover) dependentLoops(current *obligation) []*loop {
	return prover.loopsBehind(append([]smt.Term{current.goal, current.term}, current.path...), prover.hypotheses)
}

// loopsBehind are the loops whose state terms depend on, directly or through
// the hypotheses.
func (prover *prover) loopsBehind(terms, hypotheses []smt.Term) []*loop {
	if len(prover.loops) == settings.EmptyLength {
		return nil
	}

	mentioned := connectedConstants(terms, hypotheses)

	var dependent []*loop

	for _, candidateLoop := range prover.loops {
		for name := range mentioned {
			if candidateLoop.stateNames[name] {
				dependent = append(dependent, candidateLoop)

				break
			}
		}
	}

	return dependent
}

// connectedConstants are the constants the terms mention and every constant
// a hypothesis relates to one of them, also through others. Each hypothesis is
// read once, and joins its constants when the first one of them is reached: the
// result does not depend on the order of the hypotheses.
func connectedConstants(terms, hypotheses []smt.Term) map[string]bool {
	connected := map[string]bool{}
	for _, current := range terms {
		addConstants(connected, current)
	}

	mentioning := hypothesesByConstant(hypotheses)

	// The list grows while it is read.
	reached := slices.Collect(maps.Keys(connected))
	for index := settings.FirstElement; index < len(reached); index++ {
		for _, hypothesis := range mentioning[reached[index]] {
			reached = append(reached, hypothesis.takenInto(connected)...)
		}
	}

	return connected
}

// connection is the constants of a hypothesis, until they are taken.
type connection struct{ constants []string }

// takenInto adds the constants to others, the first time, and returns those that
// are new there.
func (current *connection) takenInto(connected map[string]bool) []string {
	further := slices.DeleteFunc(current.constants, func(constant string) bool { return connected[constant] })
	current.constants = nil

	for _, constant := range further {
		connected[constant] = true
	}

	return further
}

func hypothesesByConstant(hypotheses []smt.Term) map[string][]*connection {
	mentioning := map[string][]*connection{}

	for _, hypothesis := range hypotheses {
		current := &connection{constants: constantsOf(hypothesis)}
		for _, constant := range current.constants {
			mentioning[constant] = append(mentioning[constant], current)
		}
	}

	return mentioning
}

// constantsOf are the constants a term mentions, each once.
func constantsOf(current smt.Term) []string {
	constants := map[string]bool{}
	addConstants(constants, current)

	return slices.Collect(maps.Keys(constants))
}

func addConstants(mentioned map[string]bool, current smt.Term) {
	for _, symbol := range smt.Symbols(current) {
		if _, constant := constantIndex(symbol); constant {
			mentioned[symbol] = true
		}
	}
}

func mentionsAny(current smt.Term, names map[string]bool) bool {
	return slices.ContainsFunc(smt.Symbols(current), func(symbol string) bool { return names[symbol] })
}

// loopDecision is what deciding an obligation that depends on loops tried.
type loopDecision struct {
	// doubt is why a run that breaks the obligation may not be real, and candidate shows it.
	doubt     string
	candidate string
	spacer    []string
	unrolled  int
}

// loopOutcome is what was found about an obligation that depends on loops.
type loopOutcome int

const (
	nothingFound loopOutcome = iota
	isProvenAfterLoops
	isDisproved
	isDoubtful
)

// decideAfterLoops decides an obligation that the invariants Houdini found do not prove. A
// counterexample is the one of a run that the program can have. Otherwise it is CP200 with what
// was tried.
func (analyzer *Analyzer) decideAfterLoops(prover *prover, current *obligation, loops []*loop, candidate string) {
	tried := loopDecision{doubt: "", candidate: candidate, spacer: nil, unrolled: settings.FirstUnrolledIterations}
	report := diagnostic.UnprovenReport{
		Location:   analyzer.location(prover.file, current.node),
		Function:   prover.name,
		Obligation: current.what,
		Condition:  current.condition,
		Hypotheses: prover.hypothesisText,
		Reason:     "",
		Candidate:  "",
		Suggestion: suggestionForUnanalysed(current),
	}

	switch prover.searchAfterLoops(current, loops, &tried) {
	case isProvenAfterLoops:
		analyzer.proved++

		return
	case isDisproved:
		analyzer.reportLoopCounterexample(prover, current, tried.candidate)

		return
	case isDoubtful:
		report.Reason = tried.doubt
	default:
		report.Reason = loopReason(loops, &tried, prover.analyzer.solver.WithLimit(settings.SpacerLimit).Rlimit)
		report.Suggestion = "guard the values the loop changes so that a library condition holds after every " +
			"iteration (for example, keep a sum finite), or compute them in a function with a contract"
	}

	report.Candidate = tried.candidate
	analyzer.reportUnproven(prover.file, current.node, &report)
}

// searchAfterLoops looks for a proof or a counterexample of an obligation that depends on loops.
// A run with the first iterations of the loops written out looks for a real counterexample; then
// the search for an invariant goes on with more candidates, and with Spacer over the boolean
// abstraction of the candidates of each loop it depends on; then longer runs are looked at. A run
// that breaks the obligation, but depends on a value that is not known, ends the search: an
// invariant would hold for that run too. The short runs come first, because they cost z3 less, and
// a counterexample leaves nothing to search an invariant for.
func (prover *prover) searchAfterLoops(current *obligation, loops []*loop, tried *loopDecision) loopOutcome {
	for {
		answer := prover.askUnrolled(current, loops, tried.unrolled)

		switch {
		case answer.counterexample != "":
			tried.candidate = answer.counterexample

			return isDisproved
		case answer.doubt != "":
			tried.doubt, tried.candidate = answer.doubt, answer.candidate

			return isDoubtful
		case answer.isProven, tried.spacer == nil && prover.findsInvariant(current, loops, tried):
			return isProvenAfterLoops
		case answer.isSettled, answer.isUndecided,
			tried.unrolled*settings.UnrolledGrowth > settings.MaximumUnrolledIterations:
			return nothingFound
		default:
			tried.unrolled *= settings.UnrolledGrowth
		}
	}
}

// findsInvariant looks for an invariant that proves an obligation.
func (prover *prover) findsInvariant(current *obligation, loops []*loop, tried *loopDecision) bool {
	if prover.holdsStronger(current) {
		return true
	}

	for _, dependent := range slices.Backward(loops) {
		answer := prover.spacer(dependent, current)
		if answer == "" {
			return true
		}

		tried.spacer = append(tried.spacer, answer)
	}

	return false
}

// loopReason explains a CP200 of an obligation that depends on loops.
func loopReason(loops []*loop, tried *loopDecision, rlimit uint64) string {
	parts := make([]string, settings.EmptyLength, len(loops))

	for index, current := range loops {
		names := make([]string, settings.EmptyLength, len(current.bindings))
		for _, binding := range current.bindings {
			names = append(names, binding.name)
		}

		parts = append(parts, "the "+current.kind+" at "+current.location+" changes "+strings.Join(names, ", ")+
			"; Houdini kept ["+candidateTexts(current.kept)+"] and dropped ["+candidateTexts(current.dropped)+
			"]; Spacer over the boolean abstraction of these candidates (rlimit "+
			strconv.FormatUint(rlimit, settings.DecimalBase)+") "+tried.spacer[len(loops)-singleArgument-index])
	}

	return "no loop invariant proves it: " + strings.Join(parts, "; ") + "; unrolling up to " +
		strconv.Itoa(tried.unrolled) + iterationsText(tried.unrolled) +
		" from the start of the loop found no counterexample"
}

// reportLoopCounterexample reports a CP100 found by bounded unrolling.
func (analyzer *Analyzer) reportLoopCounterexample(prover *prover, current *obligation, counterexample string) {
	report := diagnostic.DisprovedReport{
		Location:       analyzer.location(prover.file, current.node),
		Function:       prover.name,
		Obligation:     current.what,
		Condition:      current.condition,
		Hypotheses:     prover.hypothesisText,
		Counterexample: counterexample,
	}
	analyzer.report(prover.file, current.node, diagnostic.Disproved, report.Format())
}

// spacer asks Spacer for an invariant of a loop that proves an obligation,
// over the boolean abstraction of the loop: the relation takes the boolean
// state and the truth of each candidate, never a number, because over
// Float64 state the pinned z3 answers unknown. It returns "" when the
// obligation is proven, and otherwise what Spacer answered. The invariant says
// nothing about a run that does not reach the loop, so that is asked on its own.
func (prover *prover) spacer(current *loop, obligation *obligation) string {
	query := prover.hornQuery(current, obligation)

	result, solveError := prover.analyzer.solver.WithLimit(settings.SpacerLimit).CheckHorn(query)

	switch {
	case solveError != nil:
		return "failed: " + solveError.Error()
	case result.Status == smt.Proved && prover.holdsWithout(current, obligation):
		return ""
	case result.Status == smt.Proved:
		return "proved it only for a run that reaches the loop"
	case result.Status == smt.Disproved:
		return "derived false: no invariant over these candidates and the boolean state proves it"
	default:
		return "answered unknown: " + result.Reason
	}
}

// abstraction is the boolean abstraction of a loop for Spacer: the
// predicates, the boolean slots and the extra constants the clauses need.
type abstraction struct {
	predicates   []smt.Term
	booleans     []int
	declarations []smt.Declaration
}

// abstractionOf builds the abstraction of a loop for an obligation: every
// candidate Houdini dropped, and the goal when it is a predicate over the
// state, also with the length of a text of the state. The candidates Houdini kept are invariants already, and the step
// clause assumes them.
func (prover *prover) abstractionOf(current *loop, goal smt.Term) abstraction {
	predicates := candidateTerms(current.dropped)

	if overState := prover.overState(goal, current); prover.isAboutState(overState, current) {
		predicates = append(predicates, overState)
	}

	result := abstraction{predicates: predicates, booleans: nil, declarations: slices.Clone(prover.declarations)}

	for index := range current.slots {
		state := current.slots[index].state
		if state.Sort == smt.Boolean {
			result.booleans = append(result.booleans, index)
		}

		result.declarations = append(
			result.declarations,
			smt.Declaration{Name: state.Text + settings.NextNameSuffix, Sort: state.Sort},
		)
	}

	for index := range predicates {
		name := settings.PredicateNamePrefix + strconv.Itoa(index)
		result.declarations = append(
			result.declarations,
			smt.Declaration{Name: name, Sort: smt.Boolean},
			smt.Declaration{Name: name + settings.NextNameSuffix, Sort: smt.Boolean},
		)
	}

	return result
}

// application applies the invariant relation to the boolean slots and the
// predicate constants, now (suffix "") or next (suffix settings.NextNameSuffix).
func (abstracted *abstraction) application(current *loop, suffix string) smt.Application {
	arguments := make([]smt.Term, settings.EmptyLength, len(abstracted.booleans)+len(abstracted.predicates))
	for _, index := range abstracted.booleans {
		arguments = append(arguments, smt.Variable(current.slots[index].state.Text+suffix, smt.Boolean))
	}

	for index := range abstracted.predicates {
		name := settings.PredicateNamePrefix + strconv.Itoa(index) + suffix
		arguments = append(arguments, smt.Variable(name, smt.Boolean))
	}

	return smt.Application{Relation: settings.InvariantRelation, Arguments: arguments}
}

// definitions relate the predicate constants to the predicates of the state,
// now (suffix "") or next (suffix settings.NextNameSuffix).
func (abstracted *abstraction) definitions(current *loop, suffix string) []smt.Term {
	replacements := map[string]smt.Term{}

	for index := range current.slots {
		state := current.slots[index].state
		replacements[state.Text] = smt.Variable(state.Text+suffix, state.Sort)
	}

	terms := make([]smt.Term, settings.EmptyLength, len(abstracted.predicates))
	for index, predicate := range abstracted.predicates {
		name := smt.Variable(settings.PredicateNamePrefix+strconv.Itoa(index)+suffix, smt.Boolean)
		terms = append(terms, smt.Equal(name, smt.Substitute(predicate, replacements)))
	}

	return terms
}

// withHypotheses is a clause with those of the hypotheses at some positions that it depends
// on, without the definitions, which cost z3 many steps. An invariant that fewer hypotheses
// prove holds with all of them. What is left out could only show that no run gets here, and
// the whole question of the obligation, which was asked before, has looked at that.
func (prover *prover) withHypotheses(clause smt.Clause, positions []int) smt.Clause {
	terms := slices.Clone(clause.Constraints)
	for _, premise := range clause.Premises {
		terms = append(terms, premise.Arguments...)
	}

	known := prover.connectedTo(terms, prover.withoutDefinitions(positions), nil)
	clause.Constraints = append(prover.hypothesesAt(known, nil), clause.Constraints...)

	return clause
}

// hornQuery is the system of constrained Horn clauses of a loop and an
// obligation: the start of the loop satisfies the invariant, one iteration
// keeps it, and no state that satisfies it breaks the obligation.
func (prover *prover) hornQuery(current *loop, obligation *obligation) *smt.HornQuery {
	abstracted := prover.abstractionOf(current, obligation.goal)
	sorts := make([]smt.Sort, len(abstracted.booleans)+len(abstracted.predicates))

	for index := range sorts {
		sorts[index] = smt.Boolean
	}

	start := slices.Concat(current.entryPath, abstracted.definitions(current, ""))
	step := slices.Concat(candidateTerms(current.kept), current.endPath,
		abstracted.definitions(current, ""), abstracted.definitions(current, settings.NextNameSuffix))

	for index := range current.slots {
		slot := &current.slots[index]
		start = append(start, smt.Equal(slot.state, slot.initial))
		next := smt.Variable(slot.state.Text+settings.NextNameSuffix, slot.state.Sort)
		step = append(step, smt.Equal(next, slot.next))
	}

	now, next := abstracted.application(current, ""), abstracted.application(current, settings.NextNameSuffix)
	query := slices.Concat(obligation.path, abstracted.definitions(current, ""), []smt.Term{smt.Not(obligation.goal)})

	return &smt.HornQuery{
		Declarations: abstracted.declarations,
		Relations:    []smt.Relation{{Name: settings.InvariantRelation, Sorts: sorts}},
		Clauses: []smt.Clause{
			prover.withHypotheses(
				smt.Clause{Head: &now, Premises: nil, Constraints: start}, prover.knownAtStart(current),
			),
			prover.withHypotheses(
				smt.Clause{Head: &next, Premises: []smt.Application{now}, Constraints: step},
				positionsBefore(current.bodyHypotheses),
			),
			prover.withHypotheses(
				smt.Clause{Head: nil, Premises: []smt.Application{now}, Constraints: query}, prover.allPositions(),
			),
		},
	}
}

// holdsWithout reports whether an obligation is proven for every run that does not reach a loop.
func (prover *prover) holdsWithout(current *loop, obligation *obligation) bool {
	reached := len(current.entryPath)
	if len(obligation.path) >= reached && slices.Equal(obligation.path[:reached], current.entryPath) {
		// Every way to the obligation leads through the loop.
		return true
	}

	asked := prover.questionOf(obligation)
	asked.path = appendTerm(obligation.path, smt.Not(smt.And(current.entryPath...)))
	result, solveError := prover.decide(asked)

	return solveError == nil && result.Status == smt.Proved
}
