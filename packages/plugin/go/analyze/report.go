package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// finish runs the solver on every obligation and reports CP100 or CP200.
func (analyzer *Analyzer) finish(prover *prover) {
	prover.reportEndings()
	prover.assumeAwaited()

	goals := make([]smt.Term, len(prover.obligations))
	for index := range prover.obligations {
		goals[index] = prover.obligations[index].goal
	}

	known := analyzer.knownGoals(prover, goals)

	for index := range prover.obligations {
		current := &prover.obligations[index]
		isGoal := func(condition smt.Term) bool { return condition.Text == current.goal.Text }

		if known[current.goal.Text] || slices.ContainsFunc(current.path, isGoal) {
			analyzer.proved++
		} else {
			analyzer.decide(prover, current)
		}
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

	asked := prover.questionOf(current)

	result, solveError := prover.decide(asked)
	if solveError != nil {
		analyzer.reportSolverFailure(prover, current, solveError)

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
		unknown := prover.unknownValues(asked)

		confirmed, model, confirmError := prover.confirmed(asked, unknown, result.Model)
		if confirmError != nil {
			analyzer.reportSolverFailure(prover, current, confirmError)

			return
		}

		if !confirmed {
			unproven(
				"the proof depends on values the prover does not analyse: "+strings.Join(descriptions(unknown), ", "),
				renderModel(result.Model, current.shows),
				suggestionForUnanalysed(current),
			)

			return
		}

		analyzer.reportDisproved(prover, current, model)
	default:
	}
}

// suggestionForUnanalysed is how the code can show what the prover does not know.
func suggestionForUnanalysed(current *obligation) string {
	if current.condition == errorCondition {
		return "make the error where it is thrown, or test the value there: " +
			`throw error instanceof Error ? error : new Error("unexpected value", { cause: error })`
	}

	return "guard the value before using it, for example with a comparison that throws or falls back"
}

// reportSolverFailure reports an obligation for which the solver gave no answer at all.
func (analyzer *Analyzer) reportSolverFailure(prover *prover, current *obligation, solveError error) {
	analyzer.reportUnproven(prover.file, current.node, &diagnostic.UnprovenReport{
		Location:   analyzer.location(prover.file, current.node),
		Function:   prover.name,
		Obligation: current.what,
		Condition:  current.condition,
		Hypotheses: prover.hypothesisText,
		Reason:     "the solver failed: " + solveError.Error(),
		Candidate:  "",
		Suggestion: "reinstall " + settings.PluginPackage + " with its optional dependencies, which hold its z3 binary",
	})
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

// descriptions are the texts that messages show for unanalysed values.
func descriptions(unknown []opaqueValue) []string {
	texts := make([]string, settings.EmptyLength, len(unknown))
	for _, opaque := range unknown {
		texts = append(texts, opaque.what)
	}

	return texts
}

// questionOf asks whether all hypotheses and the path prove an obligation.
func (prover *prover) questionOf(current *obligation) *question {
	return &question{
		replacements: nil,
		known:        prover.allPositions(),
		path:         current.path,
		observe:      observedFor(prover.observe, current),
		goal:         current.goal,
		shown:        current.term,
		limit:        settings.DirectProofLimit,
	}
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
