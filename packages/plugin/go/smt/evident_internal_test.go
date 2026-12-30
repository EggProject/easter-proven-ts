package smt

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// chosenValues are values for the constants of a random question.
type chosenValues struct {
	numbers []float64
	flags   []bool
}

// evaluated is a term with its value in Go, whose double arithmetic is that of IEEE 754
// like the terms.
type evaluated[Value any] struct {
	value func(chosen *chosenValues) Value
	term  Term
}

type (
	number    = evaluated[float64]
	condition = evaluated[bool]
)

// questions makes random hypotheses and goals about a few numbers.
type questions struct{ random *rand.Rand }

func newQuestions(seed uint64) *questions {
	//nolint:gosec // the questions have to be the same on every run
	return &questions{random: rand.New(rand.NewPCG(seed, seed))}
}

//nolint:ireturn // the value is of the type that the list has, no interface
func one[Value any](current *questions, values []Value) Value {
	return values[current.random.IntN(len(values))]
}

// depth is how deep a condition of a question is.
func (current *questions) depth() int {
	const deepest = 3

	return singleTerm + current.random.IntN(deepest)
}

// limitsOfDoubles are the numbers where a rounding, a sign or an overflow can go wrong.
func limitsOfDoubles() []float64 {
	const half, two, three, ten, tenth = 0.5, 2, 3, 10, 0.1

	positive := []float64{
		settings.Zero, singleTerm, half, two, three, ten, tenth, exactIntegerBound, exactIntegerBound - singleTerm,
		exactIntegerBound + two, math.MaxFloat64, math.SmallestNonzeroFloat64, positiveInfinity(),
	}
	numbers := append(make([]float64, settings.EmptyLength, singleTerm+len(positive)+len(positive)), math.NaN())

	for _, limit := range positive {
		numbers = append(numbers, limit, math.Copysign(limit, settings.NegativeSign))
	}

	return numbers
}

const constantsOfQuestion = 3

func (current *questions) values() *chosenValues {
	limits := limitsOfDoubles()
	chosen := &chosenValues{numbers: nil, flags: nil}

	for range constantsOfQuestion {
		chosen.numbers = append(chosen.numbers, one(current, limits))
		chosen.flags = append(chosen.flags, one(current, []bool{true, false}))
	}

	return chosen
}

func numberName(index int) string { return "number" + strconv.Itoa(index) }

func flagName(index int) string { return "flag" + strconv.Itoa(index) }

func (current *questions) literal() number {
	stated := one(current, limitsOfDoubles())

	return number{term: Number(stated), value: func(*chosenValues) float64 { return stated }}
}

func (current *questions) variable() number {
	index := current.random.IntN(constantsOfQuestion)

	return number{
		term:  Variable(numberName(index), Float),
		value: func(chosen *chosenValues) float64 { return chosen.numbers[index] },
	}
}

func (current *questions) flag() condition {
	index := current.random.IntN(constantsOfQuestion)

	return condition{
		term:  Variable(flagName(index), Boolean),
		value: func(chosen *chosenValues) bool { return chosen.flags[index] },
	}
}

func (current *questions) number(depth int) number {
	if depth == settings.Zero {
		return one(current, []func() number{current.literal, current.variable, current.variable})()
	}

	depth--
	sum := func() number {
		return calculated("+", current.number(depth), current.number(depth),
			func(left, right float64) float64 { return left + right })
	}

	return one(current, []func() number{
		sum, sum, current.variable, current.literal,
		func() number {
			return calculated("-", current.number(depth), current.number(depth),
				func(left, right float64) float64 { return left - right })
		},
		func() number {
			return calculated("*", current.number(depth), current.number(depth),
				func(left, right float64) float64 { return left * right })
		},
		func() number {
			return calculated("/", current.number(depth), current.number(depth),
				func(left, right float64) float64 { return left / right })
		},
		func() number { return selected(current.condition(depth), current.number(depth), current.number(depth)) },
		func() number { return current.ofOneNumber(current.number(depth)) },
	})()
}

func calculated(operator string, left, right number, compute func(left, right float64) float64) number {
	return number{
		term:  Arithmetic(operator, left.term, right.term),
		value: func(chosen *chosenValues) float64 { return compute(left.value(chosen), right.value(chosen)) },
	}
}

func selected[Value any](asked condition, whenTrue, whenFalse evaluated[Value]) evaluated[Value] {
	return evaluated[Value]{
		term: IfThenElse(asked.term, whenTrue.term, whenFalse.term),
		value: func(chosen *chosenValues) Value {
			if asked.value(chosen) {
				return whenTrue.value(chosen)
			}

			return whenFalse.value(chosen)
		},
	}
}

func (current *questions) ofOneNumber(operand number) number {
	operation := one(current, []struct {
		apply func(operand float64) float64
		head  string
	}{
		{head: floatNegate, apply: func(operand float64) float64 { return -operand }},
		{head: floatMagnitude, apply: math.Abs},
		{head: withMode(floatSquareRoot, roundToNearest), apply: math.Sqrt},
		{head: withMode(roundToIntegral, roundToZero), apply: math.Trunc},
		{head: withMode(roundToIntegral, roundDown), apply: math.Floor},
		{head: withMode(roundToIntegral, roundUp), apply: math.Ceil},
	})

	return number{
		term:  apply(Float, operation.head, operand.term),
		value: func(chosen *chosenValues) float64 { return operation.apply(operand.value(chosen)) },
	}
}

func (current *questions) comparison(depth int) condition {
	operator := one(current, []struct {
		holds func(left, right float64) bool
		name  string
	}{
		{name: settings.LessThan, holds: func(left, right float64) bool { return left < right }},
		{name: settings.LessOrEqual, holds: func(left, right float64) bool { return left <= right }},
		{name: settings.GreaterThan, holds: func(left, right float64) bool { return left > right }},
		{name: settings.GreaterOrEqual, holds: func(left, right float64) bool { return left >= right }},
		{name: "===", holds: func(left, right float64) bool { return left == right }},
	})
	left, right := current.number(depth), current.number(current.random.IntN(depth+singleTerm))

	return condition{
		term:  Compare(operator.name, left.term, right.term),
		value: func(chosen *chosenValues) bool { return operator.holds(left.value(chosen), right.value(chosen)) },
	}
}

func (current *questions) aboutOneNumber(operand number) condition {
	isInfinity := func(operand float64) bool { return math.IsInf(operand, settings.EitherSign) }
	asked := one(current, []struct {
		holds func(operand float64) bool
		term  Term
	}{
		{term: IsNaN(operand.term), holds: math.IsNaN},
		{term: isInfinite(operand.term), holds: isInfinity},
		{term: IsNegative(operand.term), holds: func(operand float64) bool {
			return !math.IsNaN(operand) && math.Signbit(operand)
		}},
		{term: IsInteger(operand.term), holds: func(operand float64) bool {
			return !isInfinity(operand) && operand == math.Trunc(operand)
		}},
		{term: IsFinite(operand.term), holds: func(operand float64) bool {
			return !isInfinity(operand) && !math.IsNaN(operand)
		}},
	})

	return condition{
		term: asked.term, value: func(chosen *chosenValues) bool { return asked.holds(operand.value(chosen)) },
	}
}

func (current *questions) condition(depth int) condition {
	if depth == settings.Zero {
		return current.flag()
	}

	depth--
	compared := func() condition { return current.comparison(depth) }

	return one(current, []func() condition{
		compared, compared, compared,
		func() condition { return current.aboutOneNumber(current.number(depth)) },
		func() condition { return negation(current.condition(depth)) },
		func() condition {
			return connected(And, current.condition(depth), current.condition(depth),
				func(left, right bool) bool { return left && right })
		},
		func() condition {
			return connected(Or, current.condition(depth), current.condition(depth),
				func(left, right bool) bool { return left || right })
		},
		func() condition {
			return connected(sameConditions, current.condition(depth), current.condition(depth),
				func(left, right bool) bool { return left == right })
		},
		func() condition {
			return selected(current.condition(depth), current.condition(depth), current.condition(depth))
		},
		func() condition { return sameNumbers(current.number(depth), current.number(depth)) },
	})()
}

func negation(operand condition) condition {
	return condition{
		term: Not(operand.term), value: func(chosen *chosenValues) bool { return !operand.value(chosen) },
	}
}

func sameConditions(operands ...Term) Term {
	return Equal(operands[settings.FirstArgument], operands[settings.SecondArgument])
}

func connected(
	join func(operands ...Term) Term, left, right condition, compute func(left, right bool) bool,
) condition {
	return condition{
		term:  join(left.term, right.term),
		value: func(chosen *chosenValues) bool { return compute(left.value(chosen), right.value(chosen)) },
	}
}

// sameNumbers is the equality of SMT-LIB2: NaN is NaN, and the two zeros differ.
func sameNumbers(left, right number) condition {
	return condition{term: same(left.term, right.term), value: func(chosen *chosenValues) bool {
		first, second := left.value(chosen), right.value(chosen)

		return math.IsNaN(first) && math.IsNaN(second) || math.Float64bits(first) == math.Float64bits(second)
	}}
}

// randomQuestion are some hypotheses, a goal, and their query.
type randomQuestion struct {
	goal       condition
	hypotheses []condition
	query      Query
}

func (current *questions) next() *randomQuestion {
	const mostHypotheses = 4

	goal := current.condition(current.depth())
	question := &randomQuestion{
		goal: goal, hypotheses: nil,
		query: Query{Declarations: nil, Hypotheses: nil, Observe: nil, Limit: settings.EmptyLength, Goal: goal.term},
	}

	for index := range constantsOfQuestion {
		question.query.Declarations = append(question.query.Declarations,
			Declaration{Name: numberName(index), Sort: Float}, Declaration{Name: flagName(index), Sort: Boolean})
	}

	for range current.random.IntN(mostHypotheses + singleTerm) {
		hypothesis := current.condition(current.depth())
		question.hypotheses = append(question.hypotheses, hypothesis)
		question.query.Hypotheses = append(question.query.Hypotheses, hypothesis.term)
	}

	return question
}

// refutation are values with which the hypotheses hold and the goal does not, or nil when
// none were found.
func (current *questions) refutation(asked *randomQuestion) *chosenValues {
	const attempts = 300

	for range attempts {
		chosen := current.values()
		if !asked.goal.value(chosen) && !slices.ContainsFunc(asked.hypotheses, func(hypothesis condition) bool {
			return !hypothesis.value(chosen)
		}) {
			return chosen
		}
	}

	return nil
}

// TestNothingFalseIsEvident verifies with random questions that no goal is taken as proven
// for which there are numbers that refute it.
func TestNothingFalseIsEvident(test *testing.T) {
	test.Parallel()

	current, evident := newQuestions(settings.SeedOfQuestions), settings.EmptyLength

	for range settings.RoundsOfQuestions {
		asked := current.next()
		if !Evident(&asked.query, []Term{asked.query.Goal})[settings.FirstElement] &&
			!EvidentInCases(&asked.query, asked.query.Goal) {
			continue
		}

		evident++

		if found := current.refutation(asked); found != nil {
			test.Fatalf("evident, but refuted by %v:\n%v", *found, asked.query)
		}
	}

	if evident < settings.EvidentQuestions {
		test.Errorf("%d questions are evident, want at least %d", evident, settings.EvidentQuestions)
	}
}

// TestTrialsComputeTheTerms verifies that the values with which a goal is refuted are those
// of the terms: a wrong one would drop an invariant that holds.
func TestTrialsComputeTheTerms(test *testing.T) {
	test.Parallel()

	current := newQuestions(settings.SeedOfQuestions)

	for range settings.RoundsOfQuestions {
		asked, chosen := current.next(), current.values()
		attempt := trial{
			search:       newEvidence(&asked.query, []Term{asked.goal.term}),
			computations: trialOperations(), constants: map[string]any{}, calculated: nil,
			values: map[string]any{},
		}

		for index := range constantsOfQuestion {
			attempt.constants[numberName(index)] = chosen.numbers[index]
			attempt.constants[flagName(index)] = chosen.flags[index]
		}

		if result, expected := attempt.value(asked.goal.term.Text), asked.goal.value(chosen); result != expected {
			test.Fatalf("got %v, want %t with %v: %s", result, expected, *chosen, asked.goal.term.Text)
		}
	}
}
