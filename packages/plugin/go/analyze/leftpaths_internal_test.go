package analyze

import (
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// TestInTurnLeavesOutWhatTheWaysBeforeShow verifies that a way loses the conditions that say that
// none of the ways before it was taken, and keeps every other one.
func TestInTurnLeavesOutWhatTheWaysBeforeShow(test *testing.T) {
	test.Parallel()

	start, other := smt.Variable("start", smt.Boolean), smt.Variable("other", smt.Boolean)
	first, second := smt.Variable("first", smt.Boolean), smt.Variable("second", smt.Boolean)

	for name, example := range map[string]struct {
		ways [][]smt.Term
		want [][]smt.Term
	}{
		"one case after the other": {
			ways: [][]smt.Term{
				{start, first},
				{start, smt.Not(first), second},
				{start, smt.Not(first), smt.Not(second)},
			},
			want: [][]smt.Term{{start, first}, {start, second}, {start}},
		},
		"another start": {
			ways: [][]smt.Term{{start, first}, {other, smt.Not(first)}},
			want: [][]smt.Term{{start, first}, {other, smt.Not(first)}},
		},
		"a way with two conditions more": {
			ways: [][]smt.Term{{start, first}, {start, second, other}, {start, smt.Not(other)}},
			want: [][]smt.Term{{start, first}, {start, second, other}, {start, smt.Not(other)}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			got := inTurn(example.ways)
			if !slices.EqualFunc(got, example.want, haveSameTexts) {
				test.Errorf("the ways are %v, not %v", got, example.want)
			}
		})
	}
}

func haveSameTexts(left, right []smt.Term) bool {
	return slices.EqualFunc(left, right, func(one, other smt.Term) bool { return one.Text == other.Text })
}
