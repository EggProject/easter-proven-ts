package analyze

import (
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// PositiveInteger & PositiveOrZeroNumber is one number with both conditions. Such a type is
// also made without being written: of a type argument and the constraint of its type
// parameter, and of a field that two types of an intersection have.

// withOneCondition puts one condition in place of several for the same primitive type.
func (analyzer *Analyzer) withOneCondition(parts []*shape) []*shape {
	joined := make([]*shape, settings.EmptyLength, len(parts))

	for _, part := range parts {
		index := slices.IndexFunc(joined, func(other *shape) bool {
			return hasPredicate(part) && hasPredicate(other) && primitiveOf(part) == primitiveOf(other)
		})
		if index == notFound {
			joined = append(joined, part)
		} else {
			joined[index] = analyzer.joinedCondition(joined[index], part)
		}
	}

	return joined
}

// includesCondition reports whether every value of a primitive type is seen to fulfil the
// condition of another one.
func includesCondition(current, condition *shape) bool {
	if current.kind == shapeLiteral && primitiveOf(current) == settings.NumberName {
		number, parseError := strconv.ParseFloat(current.literal, settings.DoubleBits)

		return parseError == nil && condition.contract.Predicate.IsFulfilledBy(number)
	}

	return hasPredicate(current) && current.contract.Predicate.Implies(condition.contract.Predicate)
}

func hasPredicate(current *shape) bool {
	return current.kind == shapeScalar && current.contract.Predicate != nil
}

// joinedCondition is the stricter one of two conditions, or both.
func (analyzer *Analyzer) joinedCondition(first, second *shape) *shape {
	switch {
	case first.contract.Predicate.Implies(second.contract.Predicate):
		return first
	case second.contract.Predicate.Implies(first.contract.Predicate):
		return second
	default:
		return analyzer.scalarShape(&Contract{
			DefinitionError: nil,
			Predicate:       predicate.Both(first.contract.Predicate, second.contract.Predicate),
			Name:            first.contract.Name + intersectionSeparator + second.contract.Name,
			Primitive:       first.contract.Primitive,
		})
	}
}
