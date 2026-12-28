package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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

// relates compares two resolved types. A pair that is compared inside of its own
// comparison is undecided.
func (analyzer *Analyzer) relates(source, target *shape) relation {
	pair := shapePair{target: target, source: source}

	switch {
	case target.kind == shapeAnything && !target.unresolved:
		return related
	case analyzer.isUnknownRelation(source) || analyzer.isUnknownRelation(target) || analyzer.comparing[pair]:
		return undecidedRelation
	case source.kind == shapeNever:
		return related
	case source == target:
		if hidesType(source, map[*shape]bool{}) {
			return undecidedRelation
		}

		return related
	case target.kind == shapeNever:
		return notRelated
	}

	analyzer.comparing[pair] = true
	defer delete(analyzer.comparing, pair)

	return analyzer.partsRelate(source, target)
}

// partsRelate compares the members of unions one by one.
func (analyzer *Analyzer) partsRelate(source, target *shape) relation {
	// boolean is the union of true and false.
	sources := distributed(source)

	switch {
	case len(sources) > singleMember:
		return combined(sources, related, bothRelate, func(member *shape) relation {
			return analyzer.relates(member, target)
		})
	case target.kind == shapeUnion:
		return analyzer.relatesToUnion(source, target)
	case target.enumeration != nil:
		// A number can be assigned to an enum of numbers, and a text to none.
		return undecidedRelation
	case isPrimitiveShape(source):
		return primitiveRelates(source, target)
	default:
		return analyzer.objectRelates(source, target)
	}
}

// relatesToUnion compares a type that is no union with a union. An object can
// be split over several objects of the union, as in { kind: "a" | "b" } and
// { kind: "a" } | { kind: "b" }.
func (analyzer *Analyzer) relatesToUnion(source, target *shape) relation {
	result := combined(target.members, notRelated, eitherRelates, func(member *shape) relation {
		return analyzer.relates(source, member)
	})
	if result != notRelated || isPrimitiveShape(source) {
		return result
	}

	first := slices.IndexFunc(target.members, isStructure)
	if first != notFound && slices.ContainsFunc(target.members[first+singleMember:], isStructure) {
		return undecidedRelation
	}

	return notRelated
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

// The typeof names of the primitive types that have no condition type.
const (
	bigIntegerName = "bigint"
	symbolName     = "symbol"
)

func isPrimitiveShape(current *shape) bool {
	switch current.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapePattern:
		return true
	default:
		return false
	}
}

func isStructure(current *shape) bool { return !isPrimitiveShape(current) }

// primitiveRelates compares a number, a string, a literal and so on with a type
// that is no union.
func primitiveRelates(source, target *shape) relation {
	switch target.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeNonNullish:
		switch {
		case !primitiveFits(source, target):
			return notRelated
		case hasPredicate(target) && !includesCondition(source, target):
			// TypeScript drops the condition, and relates every number.
			return undecidedRelation
		default:
			return related
		}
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
		// undefined is a void, but void is no undefined.
		return source.kind == target.kind && source.literal == target.literal &&
			(!source.void || target.void)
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
	case strings.HasSuffix(current.literal, bigIntegerSuffix):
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
	case shapeObject, shapeIntersection:
		return analyzer.fieldsRelate(source, target)
	default:
		return undecidedRelation
	}
}

// elementsRelate compares an array or a tuple with an array.
func (analyzer *Analyzer) elementsRelate(source, target *shape) relation {
	if !source.isList() {
		return analyzer.relatesToNoElements(source)
	}

	if source.readonly && !target.readonly {
		return notRelated
	}

	return analyzer.relates(analyzer.unionOf(source.members), target.element())
}

// isObjectIntersection reports whether an intersection is an object type with
// known fields, such as Item & { extra: number }.
func (analyzer *Analyzer) isObjectIntersection(current *shape) bool {
	_, known := analyzer.objectFields(current)

	return known
}

// tuplesRelate compares two tuples element by element, as in [Item] extends [never].
func (analyzer *Analyzer) tuplesRelate(source, target *shape) relation {
	if !source.isList() {
		return analyzer.relatesToNoElements(source)
	}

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

// fieldsRelate compares two object types by their fields.
func (analyzer *Analyzer) fieldsRelate(source, target *shape) relation {
	sourceFields, sourceKnown := analyzer.objectFields(source)
	targetFields, targetKnown := analyzer.objectFields(target)

	if !sourceKnown || !targetKnown {
		return undecidedRelation
	}

	if hasNothingInCommon(sourceFields, targetFields) {
		return notRelated
	}

	return combined(targetFields, related, bothRelate, func(declared *field) relation {
		return analyzer.fieldRelates(fieldNamed(sourceFields, declared.name), declared)
	})
}

// hasNothingInCommon reports whether an object has none of the fields of a type
// whose fields are all optional: TypeScript calls it a weak type, and refuses
// such an object although no field is wrong.
func hasNothingInCommon(source, target []*field) bool {
	isRequired := func(declared *field) bool { return !declared.optional }
	isShared := func(declared *field) bool { return fieldNamed(source, declared.name) != nil }

	return len(source) > settings.EmptyLength && len(target) > settings.EmptyLength &&
		!slices.ContainsFunc(target, isRequired) && !slices.ContainsFunc(target, isShared)
}

// isMemberOfObject reports whether every object has a member of this name, also
// when its type does not say so, such as toString: the global type Object has it.
func (analyzer *Analyzer) isMemberOfObject(name string) bool {
	object := analyzer.checker.GetGlobalSymbol("Object", shimast.SymbolFlagsInterface, nil)
	if object == nil {
		return true
	}

	return slices.ContainsFunc(object.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindInterfaceDeclaration &&
			slices.ContainsFunc(declaration.Members(), func(member *shimast.Node) bool {
				declared, named := analyzer.fieldName(member)

				return named && declared == name
			})
	})
}

// fieldRelates compares a field with the one of the same name, which is nil
// when there is none.
func (analyzer *Analyzer) fieldRelates(source, target *field) relation {
	switch {
	case target.private, source == nil && analyzer.isMemberOfObject(target.name):
		return undecidedRelation
	case source == nil:
		return missingRelates(target)
	case source.private || source.optional && !target.optional:
		return notRelated
	case target.optional:
		return analyzer.optionalRelates(source, target)
	default:
		return analyzer.relates(source.shape, target.shape)
	}
}

// missingRelates compares an object that lacks a field with one that has it.
func missingRelates(target *field) relation {
	if target.optional {
		return related
	}

	return notRelated
}

// optionalRelates compares a field with an optional one, which can be undefined
// too, unless the project sets exactOptionalPropertyTypes.
func (analyzer *Analyzer) optionalRelates(source, target *field) relation {
	written := analyzer.relates(source.shape, target.shape)

	withUndefined := analyzer.relates(source.shape, optionalShape(target.shape))
	if written != withUndefined && analyzer.program.TSProgram.Options().ExactOptionalPropertyTypes.IsTrue() {
		return undecidedRelation
	}

	return withUndefined
}
