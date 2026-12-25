package analyze

import (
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
	default:
		return analyzer.partsRelate(source, target)
	}
}

// partsRelate compares the members of unions and intersections one by one.
func (analyzer *Analyzer) partsRelate(source, target *shape) relation {
	toTarget := func(member *shape) relation { return analyzer.relates(member, target) }
	fromSource := func(member *shape) relation { return analyzer.relates(source, member) }

	switch {
	case source.kind == shapeUnion:
		return combined(source.members, related, bothRelate, toTarget)
	case target.kind == shapeUnion:
		return combined(target.members, notRelated, eitherRelates, fromSource)
	case target.kind == shapeIntersection:
		return combined(target.members, related, bothRelate, fromSource)
	case isPrimitiveShape(source):
		return primitiveRelates(source, target)
	default:
		return analyzer.objectRelates(source, target)
	}
}

// combined is the relation of a whole, from those of its parts.
func combined[Part any](
	members []Part,
	start relation,
	combine func(first, second relation) relation,
	compare func(member Part) relation,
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
	case shapeScalar, shapeLiteral, shapeTypeof, shapeNonNullish:
		if primitiveFits(source, target) {
			return related
		}

		return notRelated
	case shapeArray, shapeTuple, shapeMap, shapeSet, shapeFunction, shapeNonPrimitive, shapeInstance:
		return notRelated
	default:
		if isNullish(source) {
			return notRelated
		}

		return undecidedRelation
	}
}

func primitiveFits(source, target *shape) bool {
	switch target.kind {
	case shapeScalar:
		return primitiveOf(source) == target.contract.Primitive
	case shapeLiteral:
		return source.kind == target.kind && source.literal == target.literal
	case shapeTypeof:
		return primitiveOf(source) == target.literal
	default:
		return !isNullish(source)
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
	default:
		return analyzer.structureRelates(source, target)
	}
}

// structureRelates compares two types with elements or fields.
func (analyzer *Analyzer) structureRelates(source, target *shape) relation {
	switch target.kind {
	case shapeArray:
		return analyzer.elementsRelate(source, target)
	case shapeTuple:
		return analyzer.tuplesRelate(source, target)
	case shapeObject:
		return analyzer.fieldsRelate(source, target)
	default:
		return undecidedRelation
	}
}

// elementsRelate compares an array or a tuple with an array.
func (analyzer *Analyzer) elementsRelate(source, target *shape) relation {
	if source.kind != shapeArray && source.kind != shapeTuple {
		return undecidedRelation
	}

	if source.readonly && !target.readonly {
		return notRelated
	}

	return analyzer.relates(unionOf(source.members), target.element())
}

// isObjectIntersection reports whether an intersection is an object type with
// known fields, such as Item & { extra: number }.
func (analyzer *Analyzer) isObjectIntersection(current *shape) bool {
	_, known := analyzer.objectFields(current)

	return known
}

// tuplesRelate compares two tuples element by element, as in [Item] extends [never].
func (analyzer *Analyzer) tuplesRelate(source, target *shape) relation {
	if source.kind != shapeTuple {
		return undecidedRelation
	}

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

	return combined(targetFields, related, bothRelate, func(declared *field) relation {
		return analyzer.fieldRelates(fieldNamed(sourceFields, declared.name), declared)
	})
}

// fieldRelates compares a field with the one of the same name, which is nil
// when there is none.
func (analyzer *Analyzer) fieldRelates(source, target *field) relation {
	switch {
	case target.private:
		return undecidedRelation
	case source == nil && target.optional:
		return related
	case source == nil || source.optional && !target.optional:
		return notRelated
	default:
		return analyzer.relates(source.shape, target.shape)
	}
}
