package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// voidName is the name of the type void, whose values are those of undefined.
const voidName = "void"

// unresolvedShape is the shape of a type the plugin does not know, whose values
// it cannot check. Unlike any and unknown, it does not allow every value.
func unresolvedShape() *shape {
	resolved := anythingShape()
	resolved.unresolved = true

	return resolved
}

// unionOf is the union of shapes: a member that is a union itself is taken
// apart, a member that stands there twice is left out, and never adds nothing.
func (analyzer *Analyzer) unionOf(members []*shape) *shape {
	if index := slices.IndexFunc(members, absorbsUnion); index != notFound {
		return members[index]
	}

	var parts []*shape
	for _, member := range members {
		parts = appendMember(parts, member)
	}

	parts = withoutNarrower(parts)

	switch len(parts) {
	case settings.EmptyLength:
		return newShape(shapeNever, "never")
	case singleMember:
		return parts[elementMember]
	default:
		return analyzer.knownWhole(newShape(shapeUnion, joinedNames(parts, unionSeparator), parts...))
	}
}

// knownWhole is a union or an intersection, unless the plugin does not know one
// of its types. Then nothing can be said about a value, so that it cannot be
// checked when another part has a condition.
func (analyzer *Analyzer) knownWhole(whole *shape) *shape {
	switch {
	case !slices.ContainsFunc(whole.members, isUnresolved):
		return whole
	case analyzer.mayHaveConditions(whole, map[*shape]bool{}):
		return newShape(shapeUnsupported, whole.name)
	default:
		resolved := unresolvedShape()
		resolved.contractFree = analyzer.isContractFree(whole, map[*shape]bool{})

		return resolved
	}
}

func isUnresolved(current *shape) bool { return current.unresolved }

// withoutNarrower leaves out a contract of a union in which every number, or
// every text, is allowed: number | PositiveNumber is number.
func withoutNarrower(parts []*shape) []*shape {
	isNarrower := func(part *shape) bool {
		return part.kind == shapeScalar && part.contract.Predicate != nil &&
			slices.ContainsFunc(parts, func(other *shape) bool {
				return other.kind == shapeScalar && other.contract.Predicate == nil &&
					primitiveOf(other) == primitiveOf(part)
			})
	}

	return slices.DeleteFunc(slices.Clone(parts), isNarrower)
}

// absorbsUnion reports whether a union with this member is the member itself:
// it accepts everything, or it cannot be checked.
func absorbsUnion(member *shape) bool {
	return member.kind == shapeUnsupported || member.kind == shapeAnything && !member.unresolved
}

func appendMember(parts []*shape, member *shape) []*shape {
	switch {
	case member.kind == shapeNever:
		return parts
	case member.kind == shapeUnion && member.declaration == nil:
		for _, inner := range member.members {
			parts = appendNew(parts, inner)
		}

		return parts
	default:
		return appendNew(parts, member)
	}
}

func appendNew(parts []*shape, next *shape) []*shape {
	if slices.ContainsFunc(parts, func(part *shape) bool {
		return part == next || isSameLiteral(part, next)
	}) {
		return parts
	}

	return append(parts, next)
}

// appendAlike adds a shape, unless one that is built alike is there.
func (analyzer *Analyzer) appendAlike(parts []*shape, next *shape) []*shape {
	if slices.ContainsFunc(parts, func(part *shape) bool {
		return part == next || analyzer.identityOf(part) == analyzer.identityOf(next)
	}) {
		return parts
	}

	return append(parts, next)
}

// isSameLiteral reports whether two shapes are the same literal type. void and
// undefined, or a member of an enum and its value, are two types for TypeScript.
func isSameLiteral(first, second *shape) bool {
	return first.kind == shapeLiteral && second.kind == shapeLiteral && first.literal == second.literal &&
		first.name == second.name && first.enumerated == second.enumerated
}

func joinedNames(members []*shape, separator string) string {
	names := make([]string, settings.EmptyLength, len(members))
	for _, member := range members {
		names = append(names, member.name)
	}

	return strings.Join(names, separator)
}

// intersectionOf is the intersection of shapes. What does not change a member
// is left out: string & "price" is "price", and Item & {} is Item. A union is
// taken apart: (First | Second) & Item is First & Item | Second & Item.
func (analyzer *Analyzer) intersectionOf(members []*shape) *shape {
	if index := slices.IndexFunc(members, absorbsIntersection); index != notFound {
		return members[index]
	}

	if slices.ContainsFunc(members, isUnresolved) {
		return analyzer.partlyKnownIntersection(members)
	}

	var parts []*shape
	for _, member := range members {
		parts = appendNew(parts, member)
	}

	for _, member := range members {
		parts = slices.DeleteFunc(parts, func(part *shape) bool {
			return part != member && slices.Contains(parts, member) && analyzer.addsNothing(part, member)
		})
	}

	if len(parts) == singleMember {
		return parts[elementMember]
	}

	return analyzer.sameIntersection(parts)
}

// sameIntersection is the intersection of the parts, one shape for the same
// parts. While shapes are still being resolved, it can change with them.
func (analyzer *Analyzer) sameIntersection(parts []*shape) *shape {
	if len(analyzer.incomplete) > settings.EmptyLength {
		return analyzer.combinedIntersection(parts)
	}

	names := make([]string, settings.EmptyLength, len(parts))
	for _, part := range parts {
		names = append(names, analyzer.identityOf(part))
	}

	identity := strings.Join(names, intersectionSeparator)
	if known, found := analyzer.intersections[identity]; found {
		return known
	}

	resolved := analyzer.combinedIntersection(parts)
	analyzer.intersections[identity] = resolved

	if analyzer.depth == settings.EmptyLength {
		analyzer.mergeObjects()
	}

	return resolved
}

func (analyzer *Analyzer) combinedIntersection(parts []*shape) *shape {
	if analyzer.isEmptyIntersection(parts) {
		return newShape(shapeNever, "never")
	}

	return analyzer.distributedIntersection(parts)
}

// partlyKnownIntersection is an intersection with a type that the plugin does not
// know. An object keeps the fields that are known, and has more of them.
func (analyzer *Analyzer) partlyKnownIntersection(members []*shape) *shape {
	known := slices.DeleteFunc(slices.Clone(members), isUnresolved)
	if len(known) == settings.EmptyLength {
		return members[elementMember]
	}

	resolved := analyzer.intersectionOf(known)
	analyzer.mergeObject(resolved)

	if resolved.kind != shapeObject {
		return analyzer.knownWhole(
			newShape(shapeIntersection, joinedNames(members, intersectionSeparator), members...))
	}

	// The object is copied when it is complete: interface Item { copy?: Item & Other }.
	open := newShape(shapeObject, resolved.name)
	open.open = true

	analyzer.fillAfter(open, []*shape{resolved}, func() {
		*open = *resolved
		open.open = true
	})

	return open
}

// distributedIntersection takes the first union of an intersection apart.
func (analyzer *Analyzer) distributedIntersection(parts []*shape) *shape {
	whole := newShape(shapeIntersection, joinedNames(parts, intersectionSeparator), parts...)

	index := slices.IndexFunc(parts, func(part *shape) bool { return part.kind == shapeUnion })
	if index == notFound {
		analyzer.unmerged = append(analyzer.unmerged, whole)

		return whole
	}

	members := distributed(parts[index])
	if len(members) > settings.TypeMemberLimit {
		return whole
	}

	either := make([]*shape, settings.EmptyLength, len(members))

	for _, member := range members {
		one := slices.Clone(parts)
		one[index] = member
		either = append(either, analyzer.intersectionOf(one))
	}

	return analyzer.unionOf(either)
}

// isEmptyIntersection reports whether no value can be of all types: null and
// {}, "a" and "b", or two objects with such a field. TypeScript calls it never.
func (analyzer *Analyzer) isEmptyIntersection(parts []*shape) bool {
	for index, first := range parts {
		if slices.ContainsFunc(parts[index+singleMember:], func(second *shape) bool {
			return analyzer.excludes(first, second)
		}) {
			return true
		}
	}

	return false
}

func (analyzer *Analyzer) excludes(first, second *shape) bool {
	switch {
	case isPrimitiveShape(first) && isPrimitiveShape(second):
		return primitiveOf(first) != primitiveOf(second) ||
			first.kind == shapeLiteral && second.kind == shapeLiteral && first.literal != second.literal
	case isNonNullish(first) || isNonNullish(second):
		return isNullish(first) || isNullish(second)
	default:
		return analyzer.excludesByField(first, second)
	}
}

// excludesByField reports whether two object types have a field whose literal
// types exclude each other, such as { kind: "a" } and { kind: "b" }.
func (analyzer *Analyzer) excludesByField(first, second *shape) bool {
	firstFields, firstKnown := analyzer.objectFields(first)
	secondFields, secondKnown := analyzer.objectFields(second)

	return firstKnown && secondKnown && slices.ContainsFunc(firstFields, func(one *field) bool {
		other := fieldNamed(secondFields, one.name)

		return other != nil && !one.optional && !other.optional && one.shape.kind == shapeLiteral &&
			other.shape.kind == shapeLiteral && analyzer.excludes(one.shape, other.shape)
	})
}

// absorbsIntersection reports whether an intersection with this member is the
// member itself.
func absorbsIntersection(member *shape) bool {
	return member.kind == shapeNever || member.kind == shapeUnsupported
}

func isNonNullish(current *shape) bool { return current.kind == shapeNonNullish }

func isNullish(current *shape) bool {
	return current.kind == shapeLiteral && (current.literal == undefinedText || current.literal == "null")
}

// addsNothing reports whether every value of the shape member is one of part.
func (analyzer *Analyzer) addsNothing(part, member *shape) bool {
	switch part.kind {
	case shapeAnything:
		return true
	case shapeNonNullish, shapeNonPrimitive:
		return member.kind != shapeUnion && analyzer.relates(member, part) == related
	case shapeScalar:
		return part.contract.Predicate == nil && (member.kind == shapeScalar || member.kind == shapeLiteral) &&
			analyzer.relates(member, part) == related
	default:
		return false
	}
}
