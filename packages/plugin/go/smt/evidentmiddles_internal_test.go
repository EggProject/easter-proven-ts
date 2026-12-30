package smt

import (
	"math"
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The numbers of the middles, beside those that the package names.
const (
	thirds       = 3
	halfOfOne    = 0.5
	oneAndAHalf  = 1.5
	smallBound   = 100
	smallNumbers = 4
	comparedEnds = 2
)

// edgesOfMiddles are numbers at which a middle is rounded, and small ones.
func edgesOfMiddles() []float64 {
	edges := []float64{
		exactIntegerBound,
		exactIntegerBound - singleTerm,
		exactIntegerBound - settings.Halves,
		exactIntegerBound + settings.Halves,
		exactIntegerBound / settings.Halves,
		exactIntegerBound/settings.Halves - singleTerm,
		exactIntegerBound/settings.Halves + singleTerm,
		math.MaxFloat64,
		math.MaxFloat64 / settings.Halves,
		math.SmallestNonzeroFloat64,
		thirds * math.SmallestNonzeroFloat64,
		math.Inf(settings.PositiveSign),
		math.NaN(),
		halfOfOne,
		oneAndAHalf,
		math.Nextafter(singleTerm, settings.Halves),
	}

	small := make([]float64, smallNumbers)
	for number := range small {
		small[number] = float64(number)
	}

	return slices.Concat(edges, small, small)
}

func (current *questions) edge() float64 {
	edge := one(current, edgesOfMiddles())
	if one(current, []bool{true, false, false}) {
		return -edge
	}

	return edge
}

func (current *questions) coin() bool { return one(current, []bool{true, false}) }

// oneOf is the number of a constant of a question.
func oneOf(index int) number {
	return number{
		term:  Variable(numberName(index), Float),
		value: func(chosen *chosenValues) float64 { return chosen.numbers[index] },
	}
}

func literal(value float64) number {
	return number{term: Number(value), value: func(*chosenValues) float64 { return value }}
}

func sum(first, second number) number {
	return calculated("+", first, second, func(left, right float64) float64 { return left + right })
}

// partOf is a number divided by one that is mostly 2, and mostly rounded.
func (current *questions) partOf(operand number) number {
	divisor := literal(
		one(current, []float64{settings.Halves, settings.Halves, settings.Halves, thirds, oneAndAHalf, singleTerm}),
	)
	divided := calculated("/", operand, divisor, func(left, right float64) float64 { return left / right })

	if one(current, []bool{true, false, false, false}) {
		return divided
	}

	return current.ofOneNumber(divided)
}

// middle is a number between the first two variables, in one of the forms in which programs write it.
func (current *questions) middle() number {
	low, high := oneOf(settings.FirstElement), oneOf(settings.FirstElement+singleTerm)

	result := current.partOf(sum(low, high))
	if current.coin() {
		distance := calculated("-", high, low, func(left, right float64) float64 { return left - right })
		result = sum(low, current.partOf(distance))
	}

	if current.coin() {
		return result
	}

	return sum(result, literal(one(current, []float64{singleTerm, -singleTerm, halfOfOne, settings.Halves})))
}

// orderedEnds are hypotheses about the first two variables.
func (current *questions) orderedEnds() []Term {
	low, high := oneOf(settings.FirstElement).term, oneOf(singleTerm).term
	order := one(current, []string{settings.LessThan, settings.LessOrEqual})
	bound := one(current, []float64{
		exactIntegerBound, exactIntegerBound / settings.Halves, math.MaxFloat64 / settings.Halves, smallBound,
	})

	hypotheses := []Term{
		Compare(order, low, high), Compare(settings.LessOrEqual, high, Number(bound)),
		Compare(settings.GreaterOrEqual, low, Number(one(current, []float64{settings.Zero, -bound}))),
	}
	if one(current, []bool{true, true, false}) {
		hypotheses = append(hypotheses, IsInteger(low), IsInteger(high))
	}

	return hypotheses
}

// refutes reports whether the hypotheses of a query hold for numbers and its goal does not.
func refutes(query *Query, numbers []float64) bool {
	attempt := trial{
		search:       newEvidence(query, []Term{query.Goal}),
		computations: trialOperations(), constants: map[string]any{}, calculated: nil, values: map[string]any{},
	}
	for index := range query.Declarations {
		attempt.constants[query.Declarations[index].Name] = numbers[index]
	}

	return attempt.value(query.Goal.Text) == any(false) &&
		!slices.ContainsFunc(query.Hypotheses, func(hypothesis Term) bool {
			return attempt.value(hypothesis.Text) != any(true)
		})
}

// expectNoRefutation fails the test when random numbers refute a goal that is called evident.
func (current *questions) expectNoRefutation(test *testing.T, query *Query) {
	test.Helper()

	const tries = 40

	for range tries {
		if numbers := []float64{current.edge(), current.edge()}; refutes(query, numbers) {
			test.Fatalf("evident, but refuted by %v: %s of %v", numbers, query.Goal.Text, query.Hypotheses)
		}
	}
}

// TestNoFalseMiddleIsEvident verifies with random middles of random numbers that no order of a
// middle and an end is taken as proven that these numbers refute.
func TestNoFalseMiddleIsEvident(test *testing.T) {
	test.Parallel()

	current, evident := newQuestions(settings.SeedOfQuestions), settings.EmptyLength

	for range settings.RoundsOfQuestions {
		operator := one(current, []string{
			settings.LessThan, settings.LessOrEqual, settings.GreaterThan, settings.GreaterOrEqual,
		})
		query := &Query{
			Declarations: []Declaration{
				{Name: numberName(settings.FirstElement), Sort: Float}, {Name: numberName(singleTerm), Sort: Float},
			},
			Goal:       Compare(operator, current.middle().term, oneOf(current.random.IntN(comparedEnds)).term),
			Hypotheses: current.orderedEnds(), Observe: nil, Limit: settings.EmptyLength,
		}

		if EvidentInCases(query, query.Goal) {
			evident++

			current.expectNoRefutation(test, query)
		}
	}

	if evident < settings.EvidentQuestions {
		test.Errorf("%d questions are evident, want at least %d", evident, settings.EvidentQuestions)
	}
}
