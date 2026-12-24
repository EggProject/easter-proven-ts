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

	result, solveError := analyzer.solveInSteps(prover, current)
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
		unknown := prover.opaqueMentions(current)

		confirmed, model := analyzer.confirmed(prover, current, unknown, result.Model)
		if !confirmed {
			unproven(
				"the proof depends on values the prover does not analyse: "+strings.Join(descriptions(unknown), ", "),
				renderModel(result.Model, current.shows),
				"guard the value before using it, for example with a comparison that throws or falls back",
			)

			return
		}

		analyzer.reportDisproved(prover, current, model)
	default:
	}
}

// reportDisproved reports an obligation with its counterexample.
func (analyzer *Analyzer) reportDisproved(prover *prover, current *obligation, model []smt.Value) {
	report := diagnostic.DisprovedReport{
		Location:       analyzer.location(prover.file, current.node),
		Function:       prover.name,
		Obligation:     current.what,
		Condition:      current.condition,
		Hypotheses:     prover.hypothesisText,
		Counterexample: renderModel(model, current.shows),
	}
	analyzer.report(prover.file, current.node, diagnostic.Disproved, report.Format())
}

// solveInSteps asks z3 without the definitions first, which cost it many
// steps. Only a counterexample that a definition can exclude needs them.
func (analyzer *Analyzer) solveInSteps(prover *prover, current *obligation) (smt.Result, error) {
	result, solveError := analyzer.solve(prover, current, prover.withoutDefinitions())
	if solveError != nil || result.Status != smt.Disproved || !prover.dependsOnLengths(current) {
		return result, solveError
	}

	return analyzer.solve(prover, current, prover.hypotheses)
}

// confirmed reports whether the counterexample of an obligation is real, and
// gives its model: always when the obligation depends on no value the prover
// does not analyse, and otherwise when every such value has a witness and z3
// finds a counterexample that satisfies all of them.
func (analyzer *Analyzer) confirmed(
	prover *prover,
	current *obligation,
	unknown []opaqueValue,
	model []smt.Value,
) (bool, []smt.Value) {
	if len(unknown) == settings.EmptyLength {
		return true, model
	}

	hypotheses := slices.Clone(prover.hypotheses)

	for _, opaque := range unknown {
		if opaque.witness == nil {
			return false, nil
		}

		hypotheses = append(hypotheses, *opaque.witness)
	}

	result, solveError := analyzer.solve(prover, current, hypotheses)

	return solveError == nil && result.Status == smt.Disproved, result.Model
}

// descriptions are the texts that messages show for unanalysed values.
func descriptions(unknown []opaqueValue) []string {
	texts := make([]string, settings.EmptyLength, len(unknown))
	for _, opaque := range unknown {
		texts = append(texts, opaque.what)
	}

	return texts
}

// solve asks z3 whether the hypotheses and the path prove an obligation.
func (analyzer *Analyzer) solve(
	prover *prover,
	current *obligation,
	hypotheses []smt.Term,
) (smt.Result, error) {
	result, solveError := analyzer.solver.Check(&smt.Query{
		Declarations: prover.declarations,
		Hypotheses:   slices.Concat(hypotheses, current.path),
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
func (prover *prover) opaqueMentions(current *obligation) []opaqueValue {
	return prover.opaqueConnected(current.terms(), prover.hypotheses)
}

// terms are the goal, the value and the path of an obligation.
func (current *obligation) terms() []smt.Term {
	return append([]smt.Term{current.goal, current.term}, current.path...)
}

// dependsOnLengths reports whether an obligation depends on the length of a
// text that has a definition.
func (prover *prover) dependsOnLengths(current *obligation) bool {
	if len(prover.lengths) == settings.EmptyLength {
		return false
	}

	connected := connectedConstants(current.terms(), prover.hypotheses)

	return slices.ContainsFunc(prover.lengths, func(length *textLength) bool { return connected[length.number.Text] })
}

// opaqueConnected describes the unanalysed values the terms mention directly
// or through the hypotheses.
func (prover *prover) opaqueConnected(terms, hypotheses []smt.Term) []opaqueValue {
	connected := connectedConstants(terms, hypotheses)

	var unknown []opaqueValue

	for _, opaque := range prover.opaque {
		if connected[opaque.name] {
			unknown = append(unknown, opaque)
		}
	}

	return unknown
}

// absentLabel labels whether the value of an obligation is undefined in
// the observed values, and before the label of another observed value whether
// that one is undefined; it is not a name of the program.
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
	undefined := map[string]bool{}

	for _, observed := range values {
		if label, found := strings.CutPrefix(observed.Label, absentLabel); found {
			undefined[label] = observed.Text == settings.TrueText
		}
	}

	for _, observed := range values {
		switch {
		case observed.Label == shows:
			result = " => " + shows + " " + observed.Text
		case strings.HasPrefix(observed.Label, absentLabel):
		case undefined[observed.Label]:
			parts = append(parts, observed.Label+" = "+undefinedText)
		default:
			parts = append(parts, observed.Label+" = "+observed.Text)
		}
	}

	if undefined[""] {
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
