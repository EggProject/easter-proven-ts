package analyze

import (
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// singleGoal is the number of goals of a function with one obligation.
const singleGoal = 1

// knownGoals are the texts of the goals of a prover that need no question of
// their own: true, every hypothesis, and the goals without a constant that one
// common question proves. The rows of a table of literals have only such goals.
func (analyzer *Analyzer) knownGoals(prover *prover, goals []smt.Term) map[string]bool {
	known := prover.knownFacts()
	for _, goal := range analyzer.provenTogether(closedGoals(goals, known)) {
		known[goal.Text] = true
	}

	return known
}

// knownFacts are the texts of true and of every hypothesis.
func (prover *prover) knownFacts() map[string]bool {
	known := map[string]bool{settings.TrueText: true}
	for index := range prover.hypotheses {
		known[prover.hypotheses[index].Text] = true
	}

	return known
}

// closedGoals are the goals without a constant that are not known, each once.
// One goal alone gets its own question anyway, so it gives none.
func closedGoals(goals []smt.Term, known map[string]bool) []smt.Term {
	var closed []smt.Term

	for _, goal := range goals {
		if !known[goal.Text] && mentionsOnly(goal, settings.EmptyLength) {
			closed = append(closed, goal)
		}
	}

	if len(closed) == singleGoal {
		return nil
	}

	listed := map[string]bool{}

	return slices.DeleteFunc(closed, func(goal smt.Term) bool {
		repeated := listed[goal.Text]
		listed[goal.Text] = true

		return repeated
	})
}

// provenTogether are the goals without a constant that z3 proves in one
// question, asked again without those the counterexample makes false. Any other
// answer proves none of them, and each gets its own question.
func (analyzer *Analyzer) provenTogether(goals []smt.Term) []smt.Term {
	for range settings.CommonQuestions {
		if len(goals) == settings.EmptyLength {
			return nil
		}

		holding, proven := analyzer.askTogether(goals)
		if proven {
			return goals
		}

		goals = holding
	}

	return nil
}

// askTogether asks z3 whether all goals hold, and otherwise returns those the
// counterexample makes true.
func (analyzer *Analyzer) askTogether(goals []smt.Term) ([]smt.Term, bool) {
	observed := make([]smt.Observed, len(goals))
	for index, goal := range goals {
		observed[index] = smt.Observed{Label: strconv.Itoa(index), Term: goal}
	}

	result, solveError := analyzer.solver.WithLimit(settings.DirectProofLimit).Check(&smt.Query{
		Declarations: nil, Hypotheses: nil, Goal: smt.And(goals...), Observe: observed,
	})
	if solveError != nil {
		return nil, false
	}

	var holding []smt.Term

	for index, shown := range result.Model {
		if shown.Text == settings.TrueText {
			holding = append(holding, goals[index])
		}
	}

	return holding, result.Status == smt.Proved
}
