package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
	case analyzer.mayHaveConditions(whole):
		return newShape(shapeUnsupported, whole.name)
	default:
		resolved := unresolvedShape()
		resolved.contractFree = analyzer.isContractFree(whole, map[*shape]bool{})

		if whole.kind == shapeUnion {
			resolved.either = whole.members
		}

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

// withoutAlike are the shapes, each that is built alike once.
func (analyzer *Analyzer) withoutAlike(parts []*shape) []*shape {
	var kept []*shape
	for _, part := range parts {
		kept = analyzer.appendAlike(kept, part)
	}

	return kept
}

// isSameLiteral reports whether two shapes are the same literal type. void and
// undefined, or a member of an enum and its value, are two types for TypeScript.
func isSameLiteral(first, second *shape) bool {
	return first.kind == shapeLiteral && second.kind == shapeLiteral && first.literal == second.literal &&
		first.name == second.name && isOneEnumeration(first, second)
}

// isOneEnumeration reports whether two values are of the same enum, or both of none.
func isOneEnumeration(first, second *shape) bool {
	if first.enumeration == nil || second.enumeration == nil {
		return first.enumeration == second.enumeration
	}

	return first.enumeration.Symbol() == second.enumeration.Symbol()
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

	parts = analyzer.withOneCondition(parts)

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

// askedByAll is what a value has to be when it goes into places of several types. When no
// value is of all of them, the types stay side by side: never would ask for nothing.
func (analyzer *Analyzer) askedByAll(types []*shape) *shape {
	joined := analyzer.intersectionOf(types)
	if findPart(joined, func(part *shape) bool { return part.kind == shapeNever }, map[*shape]bool{}) == nil {
		return joined
	}

	return newShape(shapeIntersection, joinedNames(types, intersectionSeparator), types...)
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

	if narrower := analyzer.withCommonLiterals(parts); len(narrower) < len(parts) {
		return analyzer.intersectionOf(narrower)
	}

	members := distributed(parts[index])
	if combinations(parts) > settings.TypeMemberLimit {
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

// combinations is how many members an intersection of unions has before it is known which
// of them no value can be, or one more than the limit.
func combinations(parts []*shape) int {
	count := singleMember
	for _, part := range parts {
		count = min(count*max(len(distributed(part)), singleMember), settings.TypeMemberLimit+singleMember)
	}

	return count
}

// withCommonLiterals puts the literals that two unions of literals have in common in place of
// the two, because each pair of "a" | "b" and "b" | "c" would be compared otherwise. A member
// of an enum is not the same type as its value and is left to that.
func (analyzer *Analyzer) withCommonLiterals(parts []*shape) []*shape {
	first := slices.IndexFunc(parts, isUnionOfLiterals)
	if first == notFound {
		return parts
	}

	second := slices.IndexFunc(parts[first+singleMember:], isUnionOfLiterals)
	if second == notFound {
		return parts
	}

	second += first + singleMember
	isCommon := isAmong(flattened(parts[second]))
	common := slices.DeleteFunc(flattened(parts[first]), func(member *shape) bool { return !isCommon(member) })
	narrower := slices.Delete(slices.Clone(parts), second, second+singleMember)
	narrower[first] = analyzer.unionOf(common)

	return narrower
}

func isUnionOfLiterals(current *shape) bool {
	return current.kind == shapeUnion && all(flattened(current), func(member *shape) bool {
		return isLiteralShape(member) && member.enumeration == nil && !member.void
	})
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
		return excludesPrimitive(first, second)
	case isNullish(first) || isNullish(second):
		return excludesNullish(first) || excludesNullish(second)
	default:
		return analyzer.excludesByField(first, second)
	}
}

// excludesPrimitive reports whether no value is of two primitive types.
func excludesPrimitive(first, second *shape) bool {
	if primitiveOf(first) != primitiveOf(second) {
		return true
	}

	if first.kind == shapeLiteral && second.kind == shapeLiteral && first.literal != second.literal {
		return true
	}

	return first.enumeration != nil && second.enumeration != nil && !isOneEnumeration(first, second)
}

// excludesNullish reports whether null and undefined are no values of a type that is no
// primitive one. A union is taken apart before it is asked.
func excludesNullish(current *shape) bool {
	return current.kind != shapeUnion && current.kind != shapeAnything && !isPrimitiveShape(current)
}

// excludesByField reports whether two object types have a field whose types exclude each
// other, and one of them has only literals: { kind: "a" | "b" } and { kind: "c" }.
// TypeScript leaves such a member out, and keeps one with a field that is a string and a
// number, although no value can have it either.
func (analyzer *Analyzer) excludesByField(first, second *shape) bool {
	firstFields, firstKnown := analyzer.objectFields(first)
	secondFields, secondKnown := analyzer.objectFields(second)

	return firstKnown && secondKnown && slices.ContainsFunc(firstFields, func(one *field) bool {
		other := fieldNamed(secondFields, one.name)
		if other == nil {
			return false
		}

		if (one.private || other.private) && analyzer.hasOwnPrivate(first, second, one.name) {
			return true
		}

		firstValues, secondValues := valuesOfField(one), valuesOfField(other)

		return (areLiterals(firstValues) || areLiterals(secondValues)) &&
			analyzer.areDisjoint(firstValues, secondValues)
	})
}

// hasOwnPrivate reports whether two types have different fields of one name of which one is
// private. No object has both, and TypeScript calls the intersection never.
func (analyzer *Analyzer) hasOwnPrivate(first, second *shape, name string) bool {
	one, other := analyzer.declaredField(first, name), analyzer.declaredField(second, name)
	isPrivateField := func(symbol *shimast.Symbol) bool {
		return symbol != nil && slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return declaration.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags
		})
	}

	return one != other && (isPrivateField(one) || isPrivateField(other))
}

// declaredField is the symbol of a field of a declared type, or nil.
func (analyzer *Analyzer) declaredField(owner *shape, name string) *shimast.Symbol {
	if owner.declaration == nil || owner.declaration.Symbol() == nil {
		return nil
	}

	declared := analyzer.checker.GetDeclaredTypeOfSymbol(owner.declaration.Symbol())

	return analyzer.checker.GetPropertyOfType(declared, name)
}

// valuesOfField are the types that the value of a field can have, one by one.
func valuesOfField(declared *field) []*shape {
	values := distributed(declared.shape)
	if declared.optional {
		values = append(slices.Clone(values), literalShape(undefinedText))
	}

	return values
}

func areLiterals(members []*shape) bool {
	return len(members) > settings.EmptyLength && all(members, isLiteralShape)
}

func isLiteralShape(current *shape) bool { return current.kind == shapeLiteral }

// areDisjoint reports whether no value is of a type of both unions. Two unions of literals
// are compared by a table, because each can have many.
func (analyzer *Analyzer) areDisjoint(first, second []*shape) bool {
	if len(first) == settings.EmptyLength || len(second) == settings.EmptyLength {
		return false
	}

	if areLiterals(first) && areLiterals(second) {
		return !slices.ContainsFunc(first, isAmong(second))
	}

	return all(first, func(one *shape) bool {
		return all(second, func(other *shape) bool { return analyzer.excludes(one, other) })
	})
}

// isAmong reports for a literal whether one with the same value is in a list.
func isAmong(literals []*shape) func(one *shape) bool {
	values := make(map[string]bool, len(literals))
	for _, literal := range literals {
		values[literal.literal] = true
	}

	return func(one *shape) bool { return values[one.literal] }
}

// absorbsIntersection reports whether an intersection with this member is the
// member itself.
func absorbsIntersection(member *shape) bool {
	return member.kind == shapeNever || member.kind == shapeUnsupported
}

func isNullish(current *shape) bool {
	return current.kind == shapeLiteral && (current.literal == undefinedText || current.literal == nullText)
}

// addsNothing reports whether every value of the shape member is one of part.
func (analyzer *Analyzer) addsNothing(part, member *shape) bool {
	switch part.kind {
	case shapeAnything:
		return true
	case shapeNonNullish, shapeNonPrimitive:
		return member.kind != shapeUnion && analyzer.relates(member, part) == related
	case shapeScalar, shapeTypeof:
		if hasCondition(part) {
			return member.kind == shapeLiteral && includesCondition(member, part)
		}

		return areOfPrimitives(member) && analyzer.relates(member, part) == related
	default:
		return false
	}
}

// areOfPrimitives reports whether every value of a type is a primitive one.
func areOfPrimitives(current *shape) bool { return all(flattened(current), isPrimitiveShape) }
