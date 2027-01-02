package smt

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// noCounterexample is what z3 writes when nothing breaks the question.
const noCounterexample = "unsat"

// TestProductFactsHoldForEveryProduct asks z3 for two numbers that break a fact about
// their product, among all numbers of half precision. For doubles z3 finds no answer in
// a minute; the facts do not depend on the precision (productFacts).
func TestProductFactsHoldForEveryProduct(test *testing.T) {
	test.Parallel()

	expectFactInHalfPrecision(test, times, func(product, left, right Term) Term {
		return And(productFacts(product, left, right)...)
	})
}

// TestSumFactHoldsForEverySum does the same for sums and differences.
func TestSumFactHoldsForEverySum(test *testing.T) {
	test.Parallel()

	expectFactInHalfPrecision(test, "+", sumFact)
	expectFactInHalfPrecision(test, settings.Subtraction, sumFact)
}

// expectFactInHalfPrecision fails when two numbers of half precision break a fact about the
// result of an operator.
func expectFactInHalfPrecision(test *testing.T, operator string, fact func(result, left, right Term) Term) {
	test.Helper()

	left, right, result := Variable("left", Float), Variable("right", Float), Variable("result", Float)
	inHalfPrecision := strings.NewReplacer(
		Float.SMT(), "(_ FloatingPoint 5 11)",
		Number(largestShrinkingFactor).Text, "(fp #b0 #b01111 #b0000000000)",
	)
	script := "(declare-const left " + Float.SMT() + ")(declare-const right " + Float.SMT() + ")" +
		"(define-const result " + Float.SMT() + " " + Arithmetic(operator, left, right).Text + ")" +
		"(assert (not " + written(fact(result, left, right)) + "))(check-sat)"

	output, runError := runScript(testenvironment.Z3(test), inHalfPrecision.Replace(script))
	if runError != nil {
		test.Fatal(runError)
	}

	if strings.TrimSpace(output) != noCounterexample {
		test.Errorf("a result of %s breaks a fact: %s", operator, output)
	}
}

// TestFactsHoldForDoubles checks the facts for the doubles at the edges.
func TestFactsHoldForDoubles(test *testing.T) {
	test.Parallel()

	magnitudes := []float64{
		settings.Zero, math.SmallestNonzeroFloat64, math.Nextafter(largestShrinkingFactor, settings.Zero),
		largestShrinkingFactor, math.Nextafter(largestShrinkingFactor, math.MaxFloat64), LargestSafeInteger,
		math.MaxFloat64, math.Inf(settings.PositiveSign), math.NaN(),
	}
	numbers := slices.Concat(magnitudes, negated(magnitudes))
	facts := make([]Term, settings.EmptyLength, len(numbers)*len(numbers))

	for _, left := range numbers {
		for _, right := range numbers {
			facts = append(facts, productFacts(Number(left*right), Number(left), Number(right))...)
			facts = append(facts, sumFact(Number(left+right), Number(left), Number(right)),
				sumFact(Number(left-right), Number(left), Number(right)))
		}
	}

	solver := Solver{Path: testenvironment.Z3(test), Rlimit: settings.TestResourceLimit, open: nil, answers: nil}

	result, checkError := solver.Check(&Query{
		Declarations: nil, Hypotheses: nil, Goal: And(facts...), Observe: nil,
	})
	if checkError != nil || result.Status != Proved {
		test.Errorf("a result breaks a fact: %+v %v", result, checkError)
	}
}

func negated(numbers []float64) []float64 {
	result := make([]float64, len(numbers))
	for index, number := range numbers {
		result[index] = -number
	}

	return result
}

// TestEveryProductHasOneConstant verifies that a query has a constant for each product, one
// for equal products, also for a product inside another one and inside a part with a name.
func TestEveryProductHasOneConstant(test *testing.T) {
	test.Parallel()

	price, count := Variable("price", Float), Variable("count", Float)
	total := Arithmetic(times, price, count)
	squared := Arithmetic(times, total, total)

	sum := squared
	for sum.uses == nil {
		sum = Arithmetic("+", sum, total)
	}

	solver := Solver{Path: "", Rlimit: settings.TestResourceLimit, open: nil, answers: nil}
	script := solver.Script(&Query{
		Declarations: []Declaration{{Name: price.Text, Sort: Float}, {Name: count.Text, Sort: Float}},
		Hypotheses:   []Term{Equal(squared, price)},
		Goal:         Equal(sum, count),
		Observe:      nil,
	})

	const products = 2
	if found := strings.Count(script, "("+multiplication); found != products {
		test.Errorf("%d products in place of %d:\n%s", found, products, script)
	}

	if declared := strings.Count(script, "(declare-const "+settings.ProductNamePrefix); declared != products {
		test.Errorf("%d constants in place of %d:\n%s", declared, products, script)
	}
}

// TestAPriceWithADiscountIsCheap verifies that the sign of a product costs few steps. Without
// the facts about products this proof took 10,000,000 steps, and up to 207,000,000 with the
// same assertions in another order.
func TestAPriceWithADiscountIsCheap(test *testing.T) {
	test.Parallel()

	const percent, limit = 100, 6_000_000

	price, discount := Variable("price", Float), Variable("discount", Float)
	factor := Arithmetic("-", Number(largestShrinkingFactor), Arithmetic("/", discount, Number(percent)))
	solver := Solver{Path: testenvironment.Z3(test), Rlimit: limit, open: nil, answers: nil}

	result, checkError := solver.Check(&Query{
		Declarations: []Declaration{{Name: price.Text, Sort: Float}, {Name: discount.Text, Sort: Float}},
		Hypotheses: []Term{
			IsFinite(price), Compare(settings.GreaterOrEqual, price, Number(settings.Zero)),
			Compare(settings.GreaterOrEqual, discount, Number(settings.Zero)),
			Compare(settings.LessOrEqual, discount, Number(percent)),
		},
		Goal: And(
			IsFinite(Arithmetic(times, price, factor)),
			Compare(settings.GreaterOrEqual, Arithmetic(times, price, factor), Number(settings.Zero)),
		),
		Observe: nil,
	})
	if checkError != nil || result.Status != Proved {
		test.Errorf("not proven in %d steps: %+v %v", limit, result, checkError)
	}
}

// TestTheDistanceOfIntegersIsCheap verifies that the difference of two safe integers,
// whichever is larger, is proven to be one in few steps. Without the fact about sums it took
// 76,000,000, and more than 80,000,000 with the same assertions in another order.
func TestTheDistanceOfIntegersIsCheap(test *testing.T) {
	test.Parallel()

	const limit = 30_000_000

	first, second := Variable("first", Float), Variable("second", Float)
	least := Number(settings.Zero)
	distance := IfThenElse(
		Compare(settings.GreaterThan, first, second),
		Arithmetic(settings.Subtraction, first, second), Arithmetic(settings.Subtraction, second, first),
	)
	solver := Solver{Path: testenvironment.Z3(test), Rlimit: limit, open: nil, answers: nil}

	result, checkError := solver.Check(&Query{
		Declarations: []Declaration{{Name: first.Text, Sort: Float}, {Name: second.Text, Sort: Float}},
		Hypotheses: []Term{
			IsSafeInteger(first), Compare(settings.GreaterOrEqual, first, least),
			IsSafeInteger(second), Compare(settings.GreaterOrEqual, second, least),
		},
		Goal:    And(IsSafeInteger(distance), Compare(settings.GreaterOrEqual, distance, least)),
		Observe: nil,
	})
	if checkError != nil || result.Status != Proved {
		test.Errorf("not proven in %d steps: %+v %v", limit, result, checkError)
	}
}

// TestOnlyASumInsideOfARoundingHasAFact verifies that a sum gets its fact once, and only where
// the query asks whether it is an integer, also inside a part with a name.
func TestOnlyASumInsideOfARoundingHasAFact(test *testing.T) {
	test.Parallel()

	first, second := Variable("first", Float), Variable("second", Float)
	rounded, other := Arithmetic(settings.Subtraction, first, second), Arithmetic(settings.Subtraction, second, first)

	long := And(IsInteger(rounded), Equal(other, first))
	for long.uses == nil {
		long = Or(long, And(IsInteger(rounded), Equal(other, second)))
	}

	facts := sumFacts([]Term{long, IsInteger(rounded)}, long, symbolsOf([]Term{long}))
	if len(facts) != singleTerm || written(facts[settings.FirstElement]) != written(sumFact(rounded, first, second)) {
		test.Errorf("other facts than the one about %s: %v", rounded.Text, facts)
	}
}

// TestALongSumHasNoFacts verifies that the facts about sums end at settings.MaximumSumFacts:
// each one repeats its sum, so the query would grow with the square of the operations.
func TestALongSumHasNoFacts(test *testing.T) {
	test.Parallel()

	addend := Variable("addend", Float)
	sum := addend

	for range settings.MaximumSumFacts {
		sum = Arithmetic(settings.Subtraction, sum, addend)
	}

	for _, expected := range []int{settings.MaximumSumFacts, settings.EmptyLength} {
		goal := IsInteger(sum)
		if facts := sumFacts([]Term{goal}, goal, symbolsOf([]Term{goal})); len(facts) != expected {
			test.Errorf("%d facts in place of %d about %s", len(facts), expected, sum.Text)
		}

		sum = Arithmetic(settings.Subtraction, sum, addend)
	}
}

// TestOtherSumsKeepTheFactsOfTheGoal verifies that the goal keeps the fact about its sum when
// the hypotheses ask about more than settings.MaximumSumFacts others: with four unrelated checks
// in front of it, the distance of two integers was not proven any more.
func TestOtherSumsKeepTheFactsOfTheGoal(test *testing.T) {
	test.Parallel()

	larger, smaller := Variable("larger", Float), Variable("smaller", Float)
	goal := IsInteger(Arithmetic(settings.Subtraction, larger, smaller))
	formulas := slices.Grow([]Term{goal}, settings.MaximumSumFacts)

	for number := range settings.MaximumSumFacts {
		formulas = append(formulas, IsInteger(Arithmetic(settings.Subtraction, larger, Number(float64(number)))))
	}

	facts := sumFacts(formulas, goal, symbolsOf(formulas))
	if len(facts) != singleTerm {
		test.Fatalf("%d facts in place of the one about the goal", len(facts))
	}

	expected := sumFact(Arithmetic(settings.Subtraction, larger, smaller), larger, smaller)
	if written(facts[settings.FirstElement]) != written(expected) {
		test.Errorf("another fact than the one about the goal: %s", written(facts[settings.FirstElement]))
	}
}
