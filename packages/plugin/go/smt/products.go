package smt

import (
	"math"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// multiplication is the SMT-LIB2 spelling of the product of two doubles, without the
// rounding mode.
const multiplication = "fp.mul"

// times is the multiplication of JavaScript.
const times = "*"

const (
	// largestShrinkingFactor is the largest factor that makes no number larger.
	largestShrinkingFactor = 1
	// largestHalvingFactor is a factor that makes every number but zero smaller. Near the
	// smallest double a larger one does not: that number times 0.6 is itself.
	largestHalvingFactor = 0.5
)

// The places in the list of an operation on two doubles: (fp.mul RNE left right).
const (
	leftOfOperation  = 2
	rightOfOperation = 3
	operationLength  = 4
)

// products gives every product of a query a constant of its own, with facts about it. To
// z3 a product is a circuit of thousands of gates, and how long it searches in there
// depends on chance: a price times one minus a discount took between 10,000,000 and
// 207,000,000 steps, by the order of the same query. The facts are true of every product,
// so they change no answer, and with them the same proof takes at most 5,000,000.
type products struct {
	// constants are the constants by the text of their product.
	constants map[string]Term
	// replaced are the terms of the definitions by their names.
	replaced     map[string]Term
	declarations []Declaration
	facts        []Term
}

// withNamedProducts are formulas in which a constant stands for each product, with the
// declarations of these constants and what holds for them. mentioned are the symbols of
// the formulas.
func withNamedProducts(formulas []Term, mentioned map[string]bool) ([]Term, products) {
	naming := products{constants: map[string]Term{}, replaced: map[string]Term{}, declarations: nil, facts: nil}
	if !mentioned[multiplication] {
		return formulas, naming
	}

	replaced := make([]Term, len(formulas))
	for index, formula := range formulas {
		replaced[index] = naming.apply(formula)
	}

	return replaced, naming
}

func (naming *products) apply(original Term) Term {
	if used := original.uses.find(original.Text); used != nil {
		return naming.definition(used)
	}

	parts := listParts(original.Text)
	if len(parts) == settings.EmptyLength {
		return original
	}

	var uses *definitions

	for index, part := range parts {
		replacement := naming.apply(termWith(part, original.Sort, original.uses))
		parts[index] = replacement.Text
		uses = uses.joined(replacement.uses)
	}

	text := settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis
	if parts[settings.FirstElement] == multiplication && len(parts) == operationLength {
		left, right := termWith(parts[leftOfOperation], Float, uses), termWith(parts[rightOfOperation], Float, uses)

		return naming.constant(text, left, right)
	}

	return namedParts(termWith(text, original.Sort, uses))
}

func (naming *products) definition(used *definition) Term {
	if known, found := naming.replaced[used.name]; found {
		return known
	}

	result := naming.apply(used.content)
	naming.replaced[used.name] = result

	return result
}

// constant is the constant of a product, which gets its definition and its facts when the
// query has the product for the first time.
func (naming *products) constant(text string, left, right Term) Term {
	if known, found := naming.constants[text]; found {
		return known
	}

	created := Variable(settings.ProductNamePrefix+strconv.Itoa(len(naming.constants)), Float)
	naming.constants[text] = created
	naming.declarations = append(naming.declarations, Declaration{Name: created.Text, Sort: Float})
	naming.facts = append(naming.facts, same(created, Arithmetic(times, left, right)))
	naming.facts = append(naming.facts, productFacts(created, left, right)...)

	return created
}

// productFacts are true of the product of any two doubles (IEEE 754-2019, 6.3 and 7.2).
// Its sign is negative when exactly one factor is negative, unless it is NaN, which only
// NaN and zero times infinity give. And a factor of at most one makes the other factor no
// larger: that holds for the exact product, and rounding keeps it, because it is
// monotonic and the other factor is a double.
func productFacts(product, left, right Term) []Term {
	isNumber := And(
		Not(IsNaN(left)), Not(IsNaN(right)),
		Not(And(isInfinite(left), isZero(right))), Not(And(isZero(left), isInfinite(right))),
	)
	hasSign := And(
		Not(IsNaN(product)),
		Equal(IsNegative(product), Not(Equal(IsNegative(left), IsNegative(right)))),
	)

	facts := []Term{
		implies(isNumber, hasSign),
		noLargerThan(product, left, right),
		noLargerThan(product, right, left),
	}

	if halves(left) {
		facts = append(facts, smallerThan(product, right, left))
	}

	if halves(right) {
		facts = append(facts, smallerThan(product, left, right))
	}

	return facts
}

// halves reports whether a factor is written as a number that makes every other one smaller, as
// in total * 0.05. Whether a loop with such a step ends rests on it.
func halves(factor Term) bool {
	parts := listParts(factor.Text)
	if len(parts) != floatingPointParts || parts[settings.FirstElement] != floatingPointLiteral {
		return false
	}

	literal := literalRange(parts[settings.SecondArgument:], nil)

	return math.Max(math.Abs(literal.low), math.Abs(literal.high)) <= largestHalvingFactor
}

// smallerThan says that a product is smaller than one factor when the other one is at most one
// half: half of a double other than zero is smaller than it, also where it is rounded, and
// rounding is monotonic.
func smallerThan(product, factor, other Term) Term {
	atMostHalf := apply(Boolean, floatLessOrEqual, absolute(other), Number(largestHalvingFactor))

	return implies(
		And(atMostHalf, Not(isZero(factor)), IsFinite(factor)),
		apply(Boolean, floatLessThan, absolute(product), absolute(factor)),
	)
}

// noLargerThan says that a product is no larger than one factor when the other one is at
// most one.
func noLargerThan(product, factor, other Term) Term {
	atMostOne := apply(Boolean, floatLessOrEqual, absolute(other), Number(largestShrinkingFactor))

	return implies(
		And(atMostOne, Not(isInfinite(factor)), Not(IsNaN(factor))),
		apply(Boolean, floatLessOrEqual, absolute(product), absolute(factor)),
	)
}
