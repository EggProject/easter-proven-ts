package smt

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// orderedPair is two numbers of which a query asks whether the first is at most the second.
type orderedPair struct {
	smaller, larger Term
}

func (pair *orderedPair) text() string { return pair.smaller.Text + settings.Space + pair.larger.Text }

// said says that the first number is at most the second.
func (pair *orderedPair) said() Term { return isOrdered(pair.smaller, pair.larger) }

func isOrdered(smaller, larger Term) Term { return apply(Boolean, floatLessOrEqual, smaller, larger) }

// monotoneFacts say that a sum grows with its parts: rounding keeps the order, so left + right
// is at most first + second when left is at most first and right is at most second. This holds
// of every Float64 number, also where a sum is too large to be exact (Conchon et al., A
// three-tier strategy for reasoning about floating-point numbers in SMT).
type monotoneFacts struct {
	naming *namedSums
	seen   map[string]bool
	facts  []Term
}

func (naming *namedSums) monotone() []Term {
	found := monotoneFacts{naming: naming, seen: map[string]bool{}, facts: nil}
	for index := range naming.pairs {
		found.add(&naming.pairs[index], settings.Zero)
	}

	return found.facts
}

func (found *monotoneFacts) add(pair *orderedPair, depth int) {
	smaller, isSmallerSum := found.naming.operands(pair.smaller)
	larger, isLargerSum := found.naming.operands(pair.larger)

	if depth == settings.MaximumMonotoneDepth || !isSmallerSum && !isLargerSum || found.seen[pair.text()] {
		return
	}

	found.seen[pair.text()] = true

	first, second := smaller[settings.FirstElement], smaller[singleTerm]
	for _, other := range [][opposites]Term{larger, {larger[singleTerm], larger[settings.FirstElement]}} {
		below := [opposites]orderedPair{
			{smaller: first, larger: other[settings.FirstElement]}, {smaller: second, larger: other[singleTerm]},
		}
		conditions := And(
			below[settings.FirstElement].said(), below[singleTerm].said(),
			Not(IsNaN(pair.smaller)), Not(IsNaN(pair.larger)),
		)
		found.facts = append(found.facts, implies(conditions, pair.said()))

		for index := range below {
			found.add(&below[index], depth+singleTerm)
		}
	}
}

// operands are the two numbers whose sum a term is, and whether it is the constant of a sum.
func (naming *namedSums) operands(current Term) ([opposites]Term, bool) {
	sum, found := naming.sums[current.Text]
	if !found {
		return [opposites]Term{current, Number(settings.Zero)}, false
	}

	if sum.rightCount == takenAway {
		return [opposites]Term{sum.left, Negate(sum.right)}, true
	}

	return [opposites]Term{sum.left, sum.right}, true
}

// boundFacts say when the constant of a sum is a number, when it is finite, because the largest
// number plus 1 is the largest number again, and on which side of each part it is.
func (current *namedSum) boundFacts() []Term {
	parts := [opposites]Term{current.left, current.right}
	if current.rightCount == takenAway {
		parts[singleTerm] = Negate(current.right)
	}

	isNumber := Not(IsNaN(current.constant))
	bounds := []Term{
		implies(And(
			Not(IsNaN(current.left)), Not(IsNaN(current.right)), Or(IsFinite(current.left), IsFinite(current.right)),
		), isNumber),
		implies(And(
			IsFinite(current.left), IsFinite(current.right),
			Or(
				isWithin(current.left, singleTerm), isWithin(current.right, singleTerm),
				And(isWithin(current.left, LargestSafeInteger), isWithin(current.right, LargestSafeInteger)),
			),
		), IsFinite(current.constant)),
	}

	return slices.Concat(
		bounds,
		current.sideFacts(parts[settings.FirstElement], parts[singleTerm]),
		current.sideFacts(parts[singleTerm], parts[settings.FirstElement]),
	)
}

// sideFacts say that the sum is at least a part when the other part is at least 0, and at most
// this part when the other one is at most 0.
func (current *namedSum) sideFacts(part, other Term) []Term {
	isNumber, nothing := Not(IsNaN(current.constant)), Number(settings.Zero)

	return []Term{
		implies(And(isNumber, isOrdered(nothing, other)), isOrdered(part, current.constant)),
		implies(And(isNumber, isOrdered(other, nothing)), isOrdered(current.constant, part)),
	}
}
