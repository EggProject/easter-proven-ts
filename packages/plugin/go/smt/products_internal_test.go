package smt

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// factors are two factors and their product.
type factors struct{ left, right, product Term }

// TestProductFactsHoldForEveryProduct asks z3 for two numbers that break a fact about
// their product, among all numbers of half precision. For doubles z3 finds no answer in
// a minute; the facts do not depend on the precision (productFacts).
func TestProductFactsHoldForEveryProduct(test *testing.T) {
	test.Parallel()

	both := factors{
		left: Variable("left", Float), right: Variable("right", Float), product: Variable("result", Float),
	}
	inHalfPrecision := strings.NewReplacer(
		Float.SMT(), "(_ FloatingPoint 5 11)",
		Number(largestShrinkingFactor).Text, "(fp #b0 #b01111 #b0000000000)",
	)
	script := "(declare-const left " + Float.SMT() + ")(declare-const right " + Float.SMT() + ")" +
		"(define-const result " + Float.SMT() + " " + Arithmetic(times, both.left, both.right).Text + ")" +
		"(assert (not " + written(And(productFacts(both.product, both.left, both.right)...)) + "))(check-sat)"

	output, runError := runScript(testenvironment.Z3(test), inHalfPrecision.Replace(script))
	if runError != nil {
		test.Fatal(runError)
	}

	if strings.TrimSpace(output) != "unsat" {
		test.Errorf("a product breaks a fact: %s", output)
	}
}

// TestProductFactsHoldForDoubles checks the facts for the doubles at the edges.
func TestProductFactsHoldForDoubles(test *testing.T) {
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
		}
	}

	solver := Solver{Path: testenvironment.Z3(test), Rlimit: settings.TestResourceLimit, open: nil}

	result, checkError := solver.Check(&Query{
		Declarations: nil, Hypotheses: nil, Goal: And(facts...), Observe: nil,
	})
	if checkError != nil || result.Status != Proved {
		test.Errorf("a product breaks a fact: %+v %v", result, checkError)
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

	solver := Solver{Path: "", Rlimit: settings.TestResourceLimit, open: nil}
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
	solver := Solver{Path: testenvironment.Z3(test), Rlimit: limit, open: nil}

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
