package smt_test

import (
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

const counterName, nextName = "counter", "next"

// expectRefuted compares the goals that values refute with the expected ones.
func expectRefuted(test *testing.T, hypotheses, refutable, open []smt.Term) {
	test.Helper()

	goals := slices.Concat(open, refutable)
	query := smt.Query{
		Hypotheses: hypotheses, Goal: smt.And(goals...), Observe: nil, Limit: settings.EmptyLength,
		Declarations: []smt.Declaration{
			{Name: "content", Sort: smt.String},
			{Name: counterName, Sort: smt.Float},
			{Name: nextName, Sort: smt.Float},
		},
	}

	for index, isRefuted := range smt.Refuted(&query, goals) {
		if expected := index >= len(open); isRefuted != expected {
			test.Errorf("refuted is %t for %s", isRefuted, goals[index].Text)
		}
	}
}

// TestRefutedCalculatesARemainder verifies that values are found where a hypothesis describes the
// result of %: this result is calculated and not guessed. Before, each such question went to z3,
// which took seconds for it.
func TestRefutedCalculatesARemainder(test *testing.T) {
	test.Parallel()

	const one, two, large = 1, 2, 1000

	counter, next := smt.Variable(counterName, smt.Float), smt.Variable(nextName, smt.Float)
	described := smt.Remainder(smt.Arithmetic("+", counter, smt.Number(one)), smt.Number(two), next)

	expectRefuted(test, append([]smt.Term{
		smt.IsInteger(counter), smt.Compare(settings.GreaterOrEqual, counter, smt.Number(settings.Zero)),
		smt.Compare(settings.LessOrEqual, counter, smt.Number(large)),
	}, described.Facts...), []smt.Term{
		smt.Compare(settings.GreaterThan, next, counter),
		smt.Compare(settings.LessThan, next, counter), smt.Compare("===", next, smt.Number(one)),
	}, []smt.Term{
		smt.Compare(settings.LessThan, next, smt.Number(two)),
		smt.Compare(settings.GreaterOrEqual, next, smt.Number(settings.Zero)),
	})
}

// TestRefutedCalculatesALength is the same for the number that is the length of a text. The goals
// that hold come first: they must not keep the search from the one that does not.
func TestRefutedCalculatesALength(test *testing.T) {
	test.Parallel()

	const one, limit = 1, 100

	content := smt.Variable("content", smt.String)
	counter, length := smt.Variable(counterName, smt.Float), smt.Variable(nextName, smt.Float)
	raised := smt.Arithmetic("+", counter, smt.Number(one))

	expectRefuted(test, []smt.Term{
		smt.IsInteger(counter), smt.Compare(settings.GreaterOrEqual, counter, smt.Number(settings.Zero)),
		smt.Compare(settings.LessOrEqual, counter, smt.Number(limit)), smt.Equal(length, smt.Length(content)),
		smt.Compare(settings.LessThan, counter, length),
	}, []smt.Term{
		smt.Compare(settings.LessOrEqual, raised, smt.Number(limit)),
		smt.Compare(settings.LessThan, raised, length),
	}, []smt.Term{
		smt.Compare(settings.LessOrEqual, raised, length),
		smt.Compare(settings.GreaterOrEqual, raised, smt.Number(settings.Zero)),
	})
}

// TestRefutedHasNoDefinitionInACircle verifies that two constants that are made from each other
// keep values of their own.
func TestRefutedHasNoDefinitionInACircle(test *testing.T) {
	test.Parallel()

	counter, next := smt.Variable(counterName, smt.Float), smt.Variable(nextName, smt.Float)

	expectRefuted(test, []smt.Term{
		smt.Compare(settings.GreaterOrEqual, counter, smt.Number(settings.Zero)),
		smt.Equal(counter, next), smt.Equal(next, counter),
	}, []smt.Term{
		smt.Compare(settings.GreaterThan, next, smt.Number(settings.Zero)),
	}, []smt.Term{
		smt.Compare(settings.GreaterOrEqual, next, smt.Number(settings.Zero)),
	})
}
