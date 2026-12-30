package smt_test

import (
	"math"
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// evidentCase is a goal that follows from the ranges of the numbers, with a goal or with
// hypotheses beside it from which it does not.
type evidentCase struct {
	name       string
	hypotheses []smt.Term
	goal       smt.Term
	isEvident  bool
}

// between says that a number is an integer from low to high.
func between(value smt.Term, low, high float64) smt.Term {
	return smt.And(smt.IsInteger(value), atLeast(value, low), atMost(value, high))
}

func atLeast(value smt.Term, low float64) smt.Term {
	return smt.Compare(settings.GreaterOrEqual, value, smt.Number(low))
}

func atMost(value smt.Term, high float64) smt.Term {
	return smt.Compare(settings.LessOrEqual, value, smt.Number(high))
}

// The limits of the counter in the cases.
const (
	none = iota
	first
	belowLast
	last
	afterLast
)

const largest = smt.LargestSafeInteger

// The name of the limit in the cases.
const limitName = "limit"

// evidentCases are the steps of the usual loops, each with a wrong twin.
func evidentCases() []evidentCase {
	counter, limit := smt.Variable(counterName, smt.Float), smt.Variable(limitName, smt.Float)
	skipped, isMissing := smt.Variable("skipped", smt.Boolean), smt.Variable("isMissing", smt.Boolean)
	raised := smt.Arithmetic("+", counter, smt.Number(first))
	lowered := smt.Arithmetic("-", counter, smt.Number(first))
	isBelow := smt.Compare(settings.LessThan, counter, limit)
	present := smt.IfThenElse(isMissing, smt.Number(math.NaN()), counter)
	raisedSometimes := smt.IfThenElse(skipped, counter, raised)
	rises, falls := smt.Compare(settings.GreaterThan, raised, counter), smt.Compare(settings.LessThan, lowered, counter)
	reaches := smt.Compare(settings.LessOrEqual, raised, limit)
	nothing := smt.BooleanLiteral(false)
	inRange, inSafeRange := between(counter, none, last), between(counter, none, largest)

	return []evidentCase{
		{"counter stays an integer", []smt.Term{inRange}, between(raised, first, afterLast), true},
		{"counter passes the limit", []smt.Term{inRange}, between(raised, first, last), false},
		{"counter without a limit", []smt.Term{smt.IsInteger(counter)}, between(raised, -largest, largest), false},
		{"counter rises", []smt.Term{inSafeRange}, rises, true},
		{"counter stands still at 2^53", []smt.Term{between(counter, none, largest+first)}, rises, false},
		{"finite number stands still", []smt.Term{smt.IsFinite(counter), atLeast(counter, none)}, rises, false},
		{"counter falls", []smt.Term{between(counter, first, largest)}, falls, true},
		{"counter reaches an integer limit", []smt.Term{inSafeRange, smt.IsInteger(limit), isBelow}, reaches, true},
		{"counter jumps over a fraction", []smt.Term{inSafeRange, smt.IsFinite(limit), isBelow}, reaches, false},
		{
			"counter with a fraction jumps over an integer",
			[]smt.Term{smt.IsFinite(counter), atLeast(counter, none), smt.IsInteger(limit), isBelow},
			reaches, false,
		},
		{"counter is raised in a branch", []smt.Term{inRange}, between(raisedSometimes, none, afterLast), true},
		{
			"counter does not rise in a branch",
			[]smt.Term{inRange},
			smt.Compare(settings.GreaterThan, raisedSometimes, counter), false,
		},
		{"value is there", []smt.Term{smt.Not(isMissing), between(present, none, last)}, inRange, true},
		{"value can be missing", []smt.Term{inRange}, between(present, none, last), false},
		{"hypotheses exclude each other", []smt.Term{between(counter, last, belowLast)}, nothing, true},
		{"hypotheses allow a value", []smt.Term{between(counter, belowLast, last)}, nothing, false},
	}
}

// evidentOrders are questions about the order of numbers, some of which have no limit.
func evidentOrders() []evidentCase {
	counter, limit := smt.Variable(counterName, smt.Float), smt.Variable(limitName, smt.Float)
	middle, raised := smt.Variable("middle", smt.Float), smt.Arithmetic("+", counter, smt.Number(first))
	isBelow, isAbove := smt.Compare(settings.LessThan, counter, limit), smt.Compare(settings.GreaterThan, raised, limit)
	middleIsBelow := smt.Compare(settings.LessThan, middle, limit)
	isNotAboveMiddle := smt.Compare(settings.LessOrEqual, counter, middle)
	isNotBelowMiddle := smt.Compare(settings.GreaterOrEqual, counter, middle)
	isNotBelow := smt.Compare(settings.GreaterOrEqual, counter, limit)
	isSafe, isBeyondSafe := between(limit, none, largest), between(limit, none, largest+first)

	// The middle is not below the sum of the counter and 1.
	isNotBelowSum := smt.Compare(settings.GreaterOrEqual, middle, raised)
	isAboveCounter := smt.Compare(settings.GreaterThan, middle, counter)

	return []evidentCase{
		{"order through a sum", []smt.Term{between(counter, none, largest), isNotBelowSum}, isAboveCounter, true},
		{
			"sum stands still at a large number",
			[]smt.Term{between(counter, none, largest+first), isNotBelowSum},
			isAboveCounter, false,
		},
		{"numbers that are never equal", []smt.Term{isBelow}, smt.Not(smt.Equal(counter, limit)), true},
		{"numbers that may be equal", []smt.Term{isNotBelow}, smt.Not(smt.Equal(counter, limit)), false},
		{"equal numbers may be two zeros", []smt.Term{isNotBelow, smt.Not(isBelow)}, smt.Equal(counter, limit), false},
		{"order through a middle", []smt.Term{isNotAboveMiddle, middleIsBelow}, isBelow, true},
		{"middle is not above", []smt.Term{isNotBelowMiddle, middleIsBelow}, isBelow, false},
		{
			"order in a circle",
			[]smt.Term{isNotAboveMiddle, middleIsBelow, isNotBelow},
			smt.BooleanLiteral(false), true,
		},
		{"start without a limit passes", []smt.Term{isNotBelow, isSafe}, isAbove, true},
		{"start stands still at a large number", []smt.Term{isNotBelow, isBeyondSafe}, isAbove, false},
		{"start of no known order", []smt.Term{isNotBelowMiddle, isSafe}, isAbove, false},
	}
}

// TestEvident verifies which goals need no solver.
func TestEvident(test *testing.T) {
	test.Parallel()

	for _, current := range slices.Concat(evidentCases(), evidentOrders()) {
		test.Run(current.name, func(test *testing.T) {
			test.Parallel()

			query := smt.Query{
				Hypotheses: current.hypotheses, Goal: current.goal, Observe: nil, Limit: settings.EmptyLength,
				Declarations: []smt.Declaration{
					{
						Name: counterName,
						Sort: smt.Float,
					},
					{Name: limitName, Sort: smt.Float},
					{Name: "middle", Sort: smt.Float},
				},
			}

			evident := smt.Evident(&query, []smt.Term{current.goal})
			if evident[settings.FirstElement] != current.isEvident {
				test.Errorf("evident is %t", !current.isEvident)
			}
		})
	}
}
