package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// relation is whether every value of one type is a value of another one, for
// the compiler, which knows no contracts. What the plugin cannot tell stays
// undecided: a guess would choose the wrong branch of a conditional type.
type relation int

const (
	undecidedRelation relation = iota
	related
	notRelated
)

// bothRelate is the relation of a whole whose two parts have to be related.
func bothRelate(first, second relation) relation {
	switch {
	case first == notRelated || second == notRelated:
		return notRelated
	case first == undecidedRelation || second == undecidedRelation:
		return undecidedRelation
	default:
		return related
	}
}

// eitherRelates is the relation to a whole of which one part is enough.
func eitherRelates(first, second relation) relation {
	switch {
	case first == related || second == related:
		return related
	case first == undecidedRelation || second == undecidedRelation:
		return undecidedRelation
	default:
		return notRelated
	}
}

// relates compares two resolved types.
func (analyzer *Analyzer) relates(source, target *shape) relation {
	switch {
	case target.kind == shapeAnything && !target.unresolved:
		return related
	case analyzer.isUnknownRelation(source) || analyzer.isUnknownRelation(target):
		return undecidedRelation
	case source == target || source.kind == shapeNever:
		return related
	case target.kind == shapeNever:
		return notRelated
	case source.kind == shapeUnion:
		return combined(source.members, related, bothRelate, func(member *shape) relation {
			return analyzer.relates(member, target)
		})
	case target.kind == shapeUnion:
		return combined(target.members, notRelated, eitherRelates, func(member *shape) relation {
			return analyzer.relates(source, member)
		})
	case target.kind == shapeIntersection:
		return combined(target.members, related, bothRelate, func(member *shape) relation {
			return analyzer.relates(source, member)
		})
	case isPrimitiveShape(source):
		return primitiveRelates(source, target)
	default:
		return analyzer.objectRelates(source, target)
	}
}

func combined(
	members []*shape,
	start relation,
	combine func(first, second relation) relation,
	compare func(member *shape) relation,
) relation {
	result := start
	for _, member := range members {
		result = combine(result, compare(member))
	}

	return result
}

func (analyzer *Analyzer) isUnknownRelation(current *shape) bool {
	return current.kind == shapeAnything || current.kind == shapeUnsupported || analyzer.incomplete[current]
}

// bigIntegerName is the typeof name of a bigint.
const bigIntegerName = "bigint"

func isPrimitiveShape(current *shape) bool {
	switch current.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapePattern:
		return true
	default:
		return false
	}
}

// primitiveRelates compares a number, a string, a literal and so on with a type
// that is no union.
func primitiveRelates(source, target *shape) relation {
	switch target.kind {
	case shapeScalar:
		return isRelated(primitiveOf(source) == target.contract.Primitive)
	case shapeLiteral:
		return isRelated(source.kind == target.kind && source.literal == target.literal)
	case shapeTypeof:
		return isRelated(primitiveOf(source) == target.literal)
	case shapeNonNullish:
		return isRelated(!isNullish(source))
	case shapeArray, shapeTuple, shapeMap, shapeSet, shapeFunction, shapeNonPrimitive, shapeInstance:
		return notRelated
	default:
		if isNullish(source) {
			return notRelated
		}

		return undecidedRelation
	}
}

// primitiveOf is the typeof name of the values of a primitive type.
func primitiveOf(current *shape) string {
	switch {
	case current.kind == shapeScalar:
		return current.contract.Primitive
	case current.kind == shapePattern:
		return settings.StringName
	case current.kind == shapeTypeof || isNullish(current):
		return current.literal
	case current.literal == settings.TrueText || current.literal == settings.FalseText:
		return primitiveBoolean
	case isStringLiteralText(current.literal):
		return settings.StringName
	case strings.HasSuffix(current.literal, "n"):
		return bigIntegerName
	default:
		return settings.NumberName
	}
}

func isRelated(holds bool) relation {
	if holds {
		return related
	}

	return notRelated
}

// objectRelates compares an object, an array or a function with a type that is
// no union.
func (analyzer *Analyzer) objectRelates(source, target *shape) relation {
	switch {
	case target.kind == shapeNonNullish:
		return related
	case source.kind == shapeNonNullish || source.kind == shapeIntersection && !analyzer.isObjectIntersection(source):
		return undecidedRelation
	case target.kind == shapeNonPrimitive:
		return related
	case isPrimitiveShape(target):
		return notRelated
	case target.kind == shapeArray && (source.kind == shapeArray || source.kind == shapeTuple):
		if source.readonly && !target.readonly {
			return notRelated
		}

		return analyzer.relates(unionOf(source.members), target.element())
	case target.kind == shapeTuple && source.kind == shapeTuple:
		return analyzer.tuplesRelate(source, target)
	case target.kind == shapeObject && (source.kind == shapeObject || source.kind == shapeIntersection):
		return analyzer.fieldsRelate(source, target)
	default:
		return undecidedRelation
	}
}

// isObjectIntersection reports whether an intersection is an object type with
// known fields, such as Item & { extra: number }.
func (analyzer *Analyzer) isObjectIntersection(current *shape) bool {
	_, known := analyzer.objectFields(current)

	return known
}

// tuplesRelate compares two tuples element by element, as in [Item] extends [never].
func (analyzer *Analyzer) tuplesRelate(source, target *shape) relation {
	if len(source.members) != len(target.members) || source.readonly && !target.readonly {
		return notRelated
	}

	result := related
	for index, member := range source.members {
		result = bothRelate(result, analyzer.relates(member, target.members[index]))
	}

	return result
}

// fieldsRelate compares two object types by their fields. A type inside of
// itself is not followed.
func (analyzer *Analyzer) fieldsRelate(source, target *shape) relation {
	sourceFields, sourceKnown := analyzer.objectFields(source)
	targetFields, targetKnown := analyzer.objectFields(target)

	if !sourceKnown || !targetKnown || analyzer.comparing[source] {
		return undecidedRelation
	}

	analyzer.comparing[source] = true
	defer delete(analyzer.comparing, source)

	result := related

	for _, declared := range targetFields {
		index := slices.IndexFunc(sourceFields, func(candidate *field) bool { return candidate.name == declared.name })

		switch {
		case declared.private:
			return undecidedRelation
		case index == notFound && declared.optional:
		case index == notFound || sourceFields[index].optional && !declared.optional:
			return notRelated
		default:
			result = bothRelate(result, analyzer.relates(sourceFields[index].shape, declared.shape))
		}
	}

	return result
}
