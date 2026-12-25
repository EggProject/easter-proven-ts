package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	unionSeparator        = " | "
	intersectionSeparator = " & "
)

// unresolvedShape is the shape of a type the plugin does not know, whose values
// it cannot check. Unlike any and unknown, it does not allow every value.
func unresolvedShape() *shape {
	resolved := anythingShape()
	resolved.unresolved = true

	return resolved
}

// unionOf is the union of shapes: a member that is a union itself is taken
// apart, a member that stands there twice is left out, and never adds nothing.
func unionOf(members []*shape) *shape {
	var parts []*shape

	for _, member := range members {
		switch {
		case member.kind == shapeNever:
		case member.kind == shapeUnsupported, member.kind == shapeAnything && !member.unresolved:
			return member
		case member.kind == shapeUnion && member.declaration == nil:
			for _, inner := range member.members {
				parts = appendNew(parts, inner)
			}
		default:
			parts = appendNew(parts, member)
		}
	}

	switch len(parts) {
	case settings.EmptyLength:
		return newShape(shapeNever, "never")
	case singleMember:
		return parts[elementMember]
	default:
		return newShape(shapeUnion, joinedNames(parts, unionSeparator), parts...)
	}
}

func appendNew(parts []*shape, next *shape) []*shape {
	if slices.ContainsFunc(parts, func(part *shape) bool {
		return part == next || part.kind == shapeLiteral && next.kind == shapeLiteral && part.literal == next.literal
	}) {
		return parts
	}

	return append(parts, next)
}

func joinedNames(members []*shape, separator string) string {
	names := make([]string, settings.EmptyLength, len(members))
	for _, member := range members {
		names = append(names, member.name)
	}

	return strings.Join(names, separator)
}

// intersectionOf is the intersection of shapes. What does not change a member
// is left out: string & "price" is "price", and Item & {} is Item.
func (analyzer *Analyzer) intersectionOf(members []*shape) *shape {
	parts := slices.Clone(members)

	for _, member := range members {
		if member.kind == shapeNever || member.kind == shapeUnsupported {
			return member
		}

		parts = slices.DeleteFunc(parts, func(part *shape) bool {
			return part != member && slices.Contains(parts, member) && analyzer.addsNothing(part, member)
		})
	}

	if len(parts) == singleMember {
		return parts[elementMember]
	}

	if index := slices.IndexFunc(parts, isNonNullish); index != notFound {
		others := slices.Delete(slices.Clone(parts), index, index+singleMember)

		switch {
		case slices.ContainsFunc(others, isNullish):
			return newShape(shapeNever, "never")
		case len(others) == singleMember && others[elementMember].kind == shapeUnion:
			return withoutNullish(others[elementMember])
		}
	}

	return newShape(shapeIntersection, joinedNames(parts, intersectionSeparator), parts...)
}

func isNonNullish(current *shape) bool { return current.kind == shapeNonNullish }

// withoutNullish is a union without null and undefined.
func withoutNullish(union *shape) *shape {
	return unionOf(slices.DeleteFunc(slices.Clone(union.members), isNullish))
}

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
