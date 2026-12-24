package analyze

import (
	"fmt"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// finish runs the solver on every obligation and reports CP100 or CP200.
func (analyzer *Analyzer) finish(prover *prover) {
	for index := range prover.obligations {
		analyzer.decide(prover, &prover.obligations[index])
	}
}

func (analyzer *Analyzer) decide(prover *prover, current *obligation) {
	location := analyzer.location(prover.file, current.node)
	condition := current.condition
	unproven := func(reason, candidate, suggestion string) {
		analyzer.reportUnproven(prover.file, current.node, &diagnostic.UnprovenReport{
			Location:   location,
			Function:   prover.name,
			Obligation: current.what,
			Condition:  condition,
			Hypotheses: prover.hypothesisText,
			Reason:     reason,
			Candidate:  candidate,
			Suggestion: suggestion,
		})
	}

	result, solveError := analyzer.solve(prover, current)
	if solveError != nil {
		unproven(
			"the solver failed: "+solveError.Error(),
			"",
			"reinstall "+settings.PluginPackage+" with its optional dependencies, which hold its z3 binary",
		)

		return
	}

	if analyzer.decidedAfterLoops(prover, current, result) {
		return
	}

	switch result.Status {
	case smt.Proved:
		analyzer.proved++
	case smt.Unknown:
		unproven("z3 answered unknown: "+result.Reason, "", suggestionForUnknown(result.Reason))
	case smt.Disproved:
		counterexample := renderModel(result.Model, current.shows)

		unknown := prover.opaqueMentions(current)
		if len(unknown) > settings.EmptyLength {
			unproven(
				"the proof depends on values the prover does not analyse: "+strings.Join(unknown, ", "),
				counterexample,
				"guard the value before using it, for example with a comparison that throws or falls back",
			)

			return
		}

		report := diagnostic.DisprovedReport{
			Location:       location,
			Function:       prover.name,
			Obligation:     current.what,
			Condition:      condition,
			Hypotheses:     prover.hypothesisText,
			Counterexample: counterexample,
		}
		analyzer.report(prover.file, current.node, diagnostic.Disproved, report.Format())
	default:
	}
}

// solve asks z3 whether the hypotheses and the path prove an obligation.
func (analyzer *Analyzer) solve(prover *prover, current *obligation) (smt.Result, error) {
	result, solveError := analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(prover.hypotheses, current.path),
		Goal:         current.goal,
		Observe:      observedFor(prover.observe, current),
	})
	if solveError != nil {
		return result, fmt.Errorf("deciding %s: %w", current.what, solveError)
	}

	return result, nil
}

// decidedAfterLoops decides an obligation the first query does not prove
// when it depends on the state of loops, and reports whether it did.
func (analyzer *Analyzer) decidedAfterLoops(prover *prover, current *obligation, result smt.Result) bool {
	if result.Status == smt.Proved {
		return false
	}

	loops := prover.dependentLoops(current)
	if len(loops) == settings.EmptyLength {
		return false
	}

	analyzer.decideAfterLoops(prover, current, loops, allowedState(result, current.shows))

	return true
}

// allowedState describes the counterexample of a query whose loop states
// are only constrained by their invariants: a state the invariants allow,
// which no run may reach.
func allowedState(result smt.Result, shows string) string {
	if result.Status != smt.Disproved {
		return ""
	}

	return "a state the loop invariants allow, which a run may not reach: " + renderModel(result.Model, shows)
}

// opaqueMentions describes the unanalysed values an obligation depends on:
// those its goal, value or path mentions, and those a hypothesis relates to
// a constant it depends on, repeated until nothing is added. A disproof can
// rely on any of them.
func (prover *prover) opaqueMentions(current *obligation) []string {
	return prover.opaqueConnected(append([]smt.Term{current.goal, current.term}, current.path...), prover.hypotheses)
}

// opaqueConnected describes the unanalysed values the terms mention directly
// or through the hypotheses.
func (prover *prover) opaqueConnected(terms, hypotheses []smt.Term) []string {
	connected := connectedConstants(terms, hypotheses)

	var unknown []string

	for _, opaque := range prover.opaque {
		if connected[opaque.name] {
			unknown = append(unknown, opaque.what)
		}
	}

	return unknown
}

// absentLabel labels whether the value of an obligation is undefined in
// the observed values; it is not a name of the program.
const absentLabel = "\x00undefined"

// observedFor is what the counterexample of an obligation shows: the
// observed values, the value of the obligation, and whether it is undefined.
func observedFor(observe []smt.Observed, current *obligation) []smt.Observed {
	observed := slices.Clone(observe)
	if !current.hidden {
		observed = append(observed, smt.Observed{Label: current.shows, Term: current.term})
	}

	if current.absent != nil {
		observed = append(observed, smt.Observed{Label: absentLabel, Term: *current.absent})
	}

	return observed
}

// renderModel renders the observed values, then "=> <shows> <value>", or
// "=> <shows> undefined" when the value is undefined.
func renderModel(values []smt.Value, shows string) string {
	parts := make([]string, settings.EmptyLength, len(values))
	result := ""
	undefined := false

	for _, observed := range values {
		switch observed.Label {
		case shows:
			result = " => " + shows + " " + observed.Text
		case absentLabel:
			undefined = observed.Text == settings.TrueText
		default:
			parts = append(parts, observed.Label+" = "+observed.Text)
		}
	}

	if undefined {
		result = " => " + shows + " undefined"
	}

	return strings.TrimPrefix(strings.Join(parts, ", ")+result, " ")
}

func suggestionForUnknown(reason string) string {
	if strings.Contains(reason, "rlimit") {
		return "simplify the expression or split it into smaller functions with contracts"
	}

	return "simplify the expression (nonlinear floating-point arithmetic is hard for the solver)"
}
