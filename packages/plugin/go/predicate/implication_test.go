package predicate_test

import (
	"math"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	positive       = "Number.isFinite(value) && value > 0"
	positiveOrZero = "Number.isFinite(value) && value >= 0"
	positiveWhole  = "Number.isInteger(value) && value > 0"
	percent        = "Number.isFinite(value) && value >= 0 && value <= 100"
	belowFive      = "value < 5"
	notZero        = "value !== 0"

	half         = 0.5
	whole        = 1
	highest      = 100
	aboveHighest = 100.5
)

// TestImplies verifies which conditions are seen to include another one.
func TestImplies(test *testing.T) {
	test.Parallel()

	for _, one := range []struct {
		given, asked string
		want         bool
	}{
		{given: positive, asked: positiveOrZero, want: true},
		{given: positiveOrZero, asked: positive, want: false},
		{given: positiveWhole, asked: positive, want: true},
		{given: positive, asked: positiveWhole, want: false},
		{given: percent, asked: positiveOrZero, want: true},
		{given: positiveOrZero, asked: percent, want: false},
		{given: belowFive, asked: "value <= 5", want: true},
		{given: "value <= 5", asked: belowFive, want: false},
		{given: "value <= 4", asked: belowFive, want: true},
		{given: "value > 5", asked: "value < 6", want: false},
		{given: "value > 0 || value < 5", asked: "value > 0", want: false},
		{given: notZero, asked: notZero, want: true},
	} {
		given := mustParse(test, one.given, predicate.BaseNumber)
		if got := given.Implies(mustParse(test, one.asked, predicate.BaseNumber)); got != one.want {
			test.Errorf("%s implies %s: got %v, want %v", one.given, one.asked, got, one.want)
		}
	}
}

// TestIsFulfilledBy verifies which numbers are seen to fulfil a condition, and that a number
// which fulfils a condition fulfils every other one that the condition implies.
func TestIsFulfilledBy(test *testing.T) {
	test.Parallel()

	numbers := [...]float64{
		math.Inf(settings.FirstElement), -whole, settings.Zero, half, whole, highest, aboveHighest,
		math.NaN(),
	}

	for source, fulfilling := range map[string][]bool{
		positive:       {false, false, false, true, true, true, true, false},
		positiveOrZero: {false, false, true, true, true, true, true, false},
		positiveWhole:  {false, false, false, false, true, true, false, false},
		percent:        {false, false, true, true, true, true, false, false},
		notZero:        {false, false, false, false, false, false, false, false},
	} {
		condition := mustParse(test, source, predicate.BaseNumber)

		for index, number := range numbers {
			if got := condition.IsFulfilledBy(number); got != fulfilling[index] {
				test.Errorf("%s of %v: got %v", source, number, got)
			}
		}
	}
}

// TestBoth verifies that the condition for two conditions implies each of them, and that its
// source is read as the same condition.
func TestBoth(test *testing.T) {
	test.Parallel()

	first := mustParse(test, positiveWhole, predicate.BaseNumber)
	second := mustParse(test, percent, predicate.BaseNumber)
	both := predicate.Both(first, second)
	read := mustParse(test, both.Source, predicate.BaseNumber)

	if !both.Implies(first) || !both.Implies(second) || !both.Implies(read) || !read.Implies(both) {
		test.Errorf("%s does not say both conditions", both.Source)
	}
}
