package smt

import (
	"math"
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// edgesOfMiddles are numbers at which a middle is rounded, and small ones.
func edgesOfMiddles() []float64 {
	const small = 4

	edges := []float64{
		exactIntegerBound, exactIntegerBound - 1, exactIntegerBound - 2, exactIntegerBound + 2,
		exactIntegerBound / halves, exactIntegerBound/halves - 1, exactIntegerBound/halves + 1,
		math.MaxFloat64, math.MaxFloat64 / halves, math.SmallestNonzeroFloat64, 3 * math.SmallestNonzeroFloat64,
		math.Inf(settings.PositiveSign), math.NaN(), 0.5, 1.5, math.Nextafter(1, halves),
	}
	for number := range small {
		edges = append(edges, float64(number), float64(number))
	}

	return edges
}

func (current *questions) edge() float64 {
	edge := one(current, edgesOfMiddles())
	if one(current, []bool{true, false, false}) {
		return -edge
	}

	return edge
}

// middle is a number between the first two variables, in one of the forms in which programs write it.
func (current *questions) middle() number {
	variable := func(index int) number {
		return number{
			term:  Variable(numberName(index), Float),
			value: func(chosen *chosenValues) float64 { return chosen.numbers[index] },
		}
	}
	add := func(left, right number) number {
		return calculated("+", left, right, func(left, right float64) float64 { return left + right })
	}
	divided := func(operand number) number {
		divisor := one(current, []float64{halves, halves, halves, 3, 1.5, 1})
		literal := number{term: Number(divisor), value: func(*chosenValues) float64 { return divisor }}

		return calculated("/", operand, literal, func(left, right float64) float64 { return left / right })
	}
	rounded := func(operand number) number {
		if one(current, []bool{true, false, false, false}) {
			return operand
		}

		return current.ofOneNumber(operand)
	}
	low, high := variable(settings.FirstElement), variable(settings.FirstElement+singleTerm)

	result := rounded(divided(add(low, high)))
	if one(current, []bool{true, false}) {
		distance := calculated("-", high, low, func(left, right float64) float64 { return left - right })
		result = add(low, rounded(divided(distance)))
	}

	if one(current, []bool{true, false}) {
		return result
	}

	step := one(current, []float64{1, -1, 0.5, halves})

	return add(result, number{term: Number(step), value: func(*chosenValues) float64 { return step }})
}

// TestNoFalseMiddleIsEvident verifies with random middles of random numbers that no order of a
// middle and an end is taken as proven that these numbers refute.
func TestNoFalseMiddleIsEvident(test *testing.T) {
	test.Parallel()

	const tries, mostSeen = 40, 2

	current, evident := newQuestions(settings.SeedOfQuestions), settings.EmptyLength

	for range settings.RoundsOfQuestions {
		chosen := current.values()
		for index := range chosen.numbers {
			chosen.numbers[index] = current.edge()
		}

		middle, end := current.middle(), current.random.IntN(mostSeen)
		operator := one(current, []string{
			settings.LessThan, settings.LessOrEqual, settings.GreaterThan, settings.GreaterOrEqual,
		})
		low, high := Variable(numberName(settings.FirstElement), Float), Variable(numberName(singleTerm), Float)
		order := one(current, []string{settings.LessThan, settings.LessOrEqual})
		bound := one(current, []float64{exactIntegerBound, exactIntegerBound / halves, math.MaxFloat64 / halves, 100})

		hypotheses := []Term{
			Compare(order, low, high), Compare(settings.LessOrEqual, high, Number(bound)),
			Compare(settings.GreaterOrEqual, low, Number(one(current, []float64{0, -bound}))),
		}
		if one(current, []bool{true, true, false}) {
			hypotheses = append(hypotheses, IsInteger(low), IsInteger(high))
		}

		query := &Query{
			Declarations: []Declaration{
				{Name: numberName(settings.FirstElement), Sort: Float}, {Name: numberName(singleTerm), Sort: Float},
			},
			Hypotheses: hypotheses, Goal: BooleanLiteral(true), Observe: nil, Limit: settings.EmptyLength,
		}

		goal := Compare(operator, middle.term, Variable(numberName(end), Float))
		if !EvidentInCases(query, goal) {
			continue
		}

		evident++

		for range tries {
			for index := range chosen.numbers {
				chosen.numbers[index] = current.edge()
			}

			attempt := trial{
				search:       newEvidence(query, []Term{goal}),
				computations: trialOperations(), constants: map[string]any{}, calculated: nil,
				values: map[string]any{},
			}
			for index := range mostSeen {
				attempt.constants[numberName(index)] = chosen.numbers[index]
			}

			if attempt.value(goal.Text) == false && !slices.ContainsFunc(hypotheses, func(hypothesis Term) bool {
				return attempt.value(hypothesis.Text) != true
			}) {
				test.Fatalf("evident, but refuted by %v: %s of %v", chosen.numbers, goal.Text, hypotheses)
			}
		}
	}

	if evident < settings.EvidentQuestions {
		test.Errorf("%d questions are evident, want at least %d", evident, settings.EvidentQuestions)
	}
}
