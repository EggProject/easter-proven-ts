package predicate

import (
	"math"
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Both is the condition that asks for two conditions over the same base.
func Both(first, second *Predicate) *Predicate {
	return &Predicate{
		Root: &Expression{
			Operator: OperatorAnd, Token: string(OperatorAnd), Arguments: []*Expression{first.Root, second.Root},
			Kind: KindApply, Number: settings.Zero, Sort: SortBoolean, Boolean: false,
		},
		Source: first.Source + " " + string(OperatorAnd) + " " + second.Source,
		Base:   first.Base,
	}
}

// Implies reports whether the text of the condition alone shows that every value of it also
// fulfils the other one: value > 0 shows value >= 0. It reports false when that is not seen,
// and never true when it does not hold.
func (predicate *Predicate) Implies(other *Predicate) bool {
	given := predicate.Conjuncts()

	return !slices.ContainsFunc(other.Conjuncts(), func(asked *Predicate) bool {
		return !slices.ContainsFunc(given, func(one *Predicate) bool { return impliesPart(one.Root, asked.Root) })
	})
}

// IsFulfilledBy reports whether a number is seen to fulfil the condition, and never true when
// it does not.
func (predicate *Predicate) IsFulfilledBy(number float64) bool {
	return !slices.ContainsFunc(predicate.Conjuncts(), func(part *Predicate) bool {
		return !allowsNumber(part.Root, number)
	})
}

func allowsNumber(asked *Expression, number float64) bool {
	if asked.Kind != KindApply || asked.Left().Kind != KindBinder {
		return false
	}

	isFinite := !math.IsInf(number, settings.EmptyLength) && !math.IsNaN(number)

	switch {
	case asked.Operator == OperatorIsFinite:
		return isFinite
	case asked.Operator == OperatorIsInteger:
		return isFinite && number == math.Trunc(number)
	default:
		return isBound(asked) && isWithin(asked.Operator, number, asked.Right().Number)
	}
}

func isWithin(operator Operator, number, limit float64) bool {
	switch operator {
	case OperatorGreaterOrEqual:
		return number >= limit
	case OperatorGreaterThan:
		return number > limit
	case OperatorLessOrEqual:
		return number <= limit
	default:
		return number < limit
	}
}

func impliesPart(given, asked *Expression) bool {
	if format(given) == format(asked) {
		return true
	}

	if given.Kind != KindApply || asked.Kind != KindApply {
		return false
	}

	// Number.isInteger is false for NaN and for the infinities.
	if asked.Operator == OperatorIsFinite {
		return given.Operator == OperatorIsInteger && format(given.Operand()) == format(asked.Operand())
	}

	return impliesBound(given, asked)
}

// impliesBound compares two bounds of the same value, such as value > 0 and value >= -1.
func impliesBound(given, asked *Expression) bool {
	if !isBound(given) || !isBound(asked) || format(given.Left()) != format(asked.Left()) {
		return false
	}

	limit, wanted := given.Right().Number, asked.Right().Number

	return isLowerBound(given) == isLowerBound(asked) &&
		(isWithin(asked.Operator, limit, wanted) || limit == wanted && given.Operator == asked.Operator)
}

func isLowerBound(bound *Expression) bool {
	return bound.Operator == OperatorGreaterOrEqual || bound.Operator == OperatorGreaterThan
}

// isBound reports whether an expression compares a value with a number.
func isBound(expression *Expression) bool {
	return slices.Contains([]Operator{
		OperatorGreaterOrEqual, OperatorGreaterThan, OperatorLessOrEqual, OperatorLessThan,
	}, expression.Operator) && expression.Right().Kind == KindNumber
}
