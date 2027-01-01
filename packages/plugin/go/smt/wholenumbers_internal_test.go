package smt

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestWholeNumbersAreNamed verifies what is still known of integers without a circuit that
// rounds: a choice, a literal, a negated number and one that equals another one. Nothing is
// known that does not hold.
func TestWholeNumbersAreNamed(test *testing.T) {
	test.Parallel()

	names := newCounted()
	chosen := IfThenElse(names.isCounted, names.last, Negate(names.count))
	isSame := Compare(strictEqual, names.limit, names.count)

	expected := map[string]struct {
		goal       Term
		hypotheses []Term
		status     Status
	}{
		"a choice":            {goal: IsInteger(chosen), hypotheses: nil, status: Proved},
		"an integer":          {goal: IsInteger(Number(ten)), hypotheses: nil, status: Proved},
		"a fraction":          {goal: IsInteger(Number(half)), hypotheses: nil, status: Disproved},
		"an equal number":     {goal: IsInteger(names.limit), hypotheses: []Term{isSame}, status: Proved},
		"a number of its own": {goal: IsInteger(names.limit), hypotheses: nil, status: Disproved},
		"the result of a product": {
			goal: IsInteger(Arithmetic(times, names.last, Number(half))), hypotheses: nil, status: Disproved,
		},
	}

	for name, current := range expected {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			query := names.query(current.goal, current.hypotheses...)
			// Nothing is said about limit.
			query.Hypotheses = append(query.Hypotheses[:integersOfAQuery-singleTerm:integersOfAQuery-singleTerm],
				query.Hypotheses[integersOfAQuery:]...)

			solver := Solver{
				Path: testenvironment.Z3(test), Rlimit: settings.WithoutSumsLimit, open: nil, answers: nil,
			}

			result, askError := solver.ask(withoutRoundings(query))
			if askError != nil || result.Status != current.status {
				test.Errorf("%+v %v", result, askError)
			}
		})
	}

	simpler := withoutRoundings(names.query(IsInteger(chosen)))
	if script := written(And(append(simpler.Hypotheses, simpler.Goal)...)); strings.Contains(script, roundingHead) {
		test.Errorf("a number is still rounded: %s", script)
	}
}
