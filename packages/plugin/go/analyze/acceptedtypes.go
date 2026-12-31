package analyze

import (
	"math/bits"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The object that a function is written into is compared with the one that each member is read
// from, so a project asks for many pairs of types. What concerns one of the two is found once
// here, and only the pairs that are left go to the checker.

// privateMark is in the name of a member such as #count. The checker does not ask every
// object for a static one.
const privateMark = "#"

// fittedType is what the comparisons of a type with others need of it.
type fittedType struct {
	// shown is the type that shows what its values are, or nil (shownType).
	shown *shimchecker.Type
	// keyed is the type of the values under every text, or nil when there are none or their
	// type is any, and unkeyed is set when no object of the type counts as a dictionary.
	keyed *shimchecker.Type
	// required are the names of the members that every value of the type has.
	required []string
	// before are the assertions and copies that can start from an object of the type, generic
	// those among them with a type parameter, and after the other ones whose result can be one.
	// They are nil until they are asked for.
	before, after numberSet
	generic       []retyping
	unkeyed       bool
	// undemanding is set for the type of an object that asks for no member and no call, and
	// empty when it does not state a member or a key either.
	undemanding, empty bool
	// closed is set for the type of an object literal: no object with a further member fits it.
	closed bool
}

// fitted is what is known about a type, which can be nil.
func (analyzer *Analyzer) fitted(current *shimchecker.Type) *fittedType {
	index := analyzer.memberIndex()

	known, found := index.fitted[current]
	if !found {
		shown := analyzer.shownType(current)
		keyed, unkeyed := analyzer.textValues(shown)
		known = &fittedType{
			shown: shown, required: analyzer.requiredMembers(shown), keyed: keyed, unkeyed: unkeyed,
			undemanding: analyzer.isUndemanding(shown), empty: analyzer.isEmpty(shown), closed: isLiteralType(shown),
			before: nil, after: nil, generic: nil,
		}
		index.fitted[current] = known
	}

	return known
}

// requiredMembers are the names of the members without which TypeScript accepts no object as
// one of a type.
func (analyzer *Analyzer) requiredMembers(current *shimchecker.Type) []string {
	if !isObjectAlone(current) {
		return nil
	}

	var names []string

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if property.Flags()&shimast.SymbolFlagsOptional == noFlags &&
			!strings.Contains(property.Name(), privateMark) {
			names = append(names, property.Name())
		}
	}

	return names
}

// isAccepted reports whether TypeScript accepts a value of a type where the other type
// is asked for, or one of them does not show what it is.
func (analyzer *Analyzer) isAccepted(given, asked *shimchecker.Type) bool {
	source, target := analyzer.fitted(given), analyzer.fitted(asked)
	if source.shown == nil || target.shown == nil {
		return true
	}

	return isShownAccepted(source, target) || !analyzer.isShownRefused(source, target) &&
		analyzer.checker.IsTypeAssignableTo(source.shown, target.shown)
}

// isShownAccepted reports whether it is known without the checker that TypeScript accepts a
// type for another one: {} takes every object, and an object literal without a member fits
// where none is asked for, also as a dictionary.
func isShownAccepted(source, target *fittedType) bool {
	return isObjectAlone(source.shown) && target.empty && !target.closed ||
		source.empty && !source.unkeyed && target.undemanding
}

// isUndemanding reports whether the type of an object asks for no member and no call.
func (analyzer *Analyzer) isUndemanding(current *shimchecker.Type) bool {
	return isObjectAlone(current) && !slices.ContainsFunc(
		[]shimchecker.SignatureKind{shimchecker.SignatureKindCall, shimchecker.SignatureKindConstruct},
		func(kind shimchecker.SignatureKind) bool {
			signatures := shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, kind)

			return len(signatures) != settings.EmptyLength
		}) && !slices.ContainsFunc(
		shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
		func(property *shimast.Symbol) bool { return property.Flags()&shimast.SymbolFlagsOptional == noFlags })
}

// isEmpty reports whether the type of an object states no member, no call and no key.
func (analyzer *Analyzer) isEmpty(current *shimchecker.Type) bool {
	return analyzer.isUndemanding(current) &&
		len(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)) == settings.EmptyLength &&
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) == settings.EmptyLength
}

// isShownRefused reports whether the members and the keys of two types already show that
// TypeScript does not accept the first one for the second one.
func (analyzer *Analyzer) isShownRefused(source, target *fittedType) bool {
	if analyzer.lacksMember(source, target) || analyzer.exceeds(source, target) {
		return true
	}

	return target.keyed != nil && (source.unkeyed ||
		source.keyed != nil && analyzer.lacksMember(analyzer.fitted(source.keyed), analyzer.fitted(target.keyed)))
}

func (analyzer *Analyzer) lacksMember(source, target *fittedType) bool {
	return isObjectAlone(source.shown) && slices.ContainsFunc(target.required, func(name string) bool {
		return analyzer.checker.GetPropertyOfType(source.shown, name) == nil
	})
}

// exceeds reports whether an object of a type has a member that the type of an object literal
// does not have.
func (analyzer *Analyzer) exceeds(source, target *fittedType) bool {
	return target.closed && isObjectAlone(source.shown) && slices.ContainsFunc(
		shimchecker.Checker_getPropertiesOfType(analyzer.checker, source.shown),
		func(property *shimast.Symbol) bool {
			return property.Flags()&shimast.SymbolFlagsOptional == noFlags &&
				analyzer.checker.GetPropertyOfType(target.shown, property.Name()) == nil
		})
}

func isLiteralType(current *shimchecker.Type) bool {
	return isObjectAlone(current) && current.ObjectFlags()&shimchecker.ObjectFlagsObjectLiteral != noFlags
}

// textValues is the type of the values that an object has under every text, and whether it has
// none: a class or an interface without an index signature. For an object literal and other
// forms the checker works one out (isObjectTypeWithInferableIndex).
func (analyzer *Analyzer) textValues(current *shimchecker.Type) (*shimchecker.Type, bool) {
	const inferred = shimast.SymbolFlagsObjectLiteral | shimast.SymbolFlagsTypeLiteral |
		shimast.SymbolFlagsEnum | shimast.SymbolFlagsValueModule

	if !isObjectAlone(current) {
		return nil, false
	}

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		switch {
		case indexed.KeyType().Flags()&shimchecker.TypeFlagsString == noFlags:
		case indexed.ValueType().Flags()&shimchecker.TypeFlagsAny != noFlags:
			return nil, false
		default:
			return indexed.ValueType(), false
		}
	}

	return nil, current.Symbol() != nil && current.Symbol().Flags()&inferred == noFlags &&
		current.Symbol().Flags()&(shimast.SymbolFlagsClass|shimast.SymbolFlagsInterface) != noFlags
}

// isApart reports whether an object of one type is never one of the other. A project asks this
// about each object that it writes into and each one that it reads, so nothing is kept for the
// two, and the checker, which keeps every answer, is not asked.
func (analyzer *Analyzer) isApart(made, seen *shimchecker.Type) bool {
	first, second := analyzer.fitted(made), analyzer.fitted(seen)

	return first.shown != nil && second.shown != nil &&
		analyzer.isShownRefused(first, second) && analyzer.isShownRefused(second, first) &&
		!analyzer.isUntyped(seen) && len(analyzer.takersOf(made)) == settings.EmptyLength &&
		!analyzer.isRetyped(made, seen) && !analyzer.isRetyped(seen, made)
}

// isObjectAlone reports whether a type is the one of an object, and no union, intersection or
// primitive type.
func isObjectAlone(current *shimchecker.Type) bool {
	return current != nil && current.Flags()&shimchecker.TypeFlagsObject != noFlags
}

// canBeOneObject reports whether TypeScript accepts an object of one type as a value
// of the other, or one of them does not show what it is.
func (analyzer *Analyzer) canBeOneObject(first, second *shimchecker.Type) bool {
	return analyzer.isAccepted(first, second) || analyzer.isAccepted(second, first)
}

// isRetyped reports whether an assertion or a copy gives an object of one type, or its
// members, the other one.
func (analyzer *Analyzer) isRetyped(before, after *shimchecker.Type) bool {
	starts, generic := analyzer.startsOf(before)

	return starts.meets(analyzer.endsIn(after)) || slices.ContainsFunc(generic, func(assertion retyping) bool {
		return analyzer.isAccepted(analyzer.targetFor(assertion, before), after)
	})
}

// startsOf are the assertions that can have an object of a type before them, and the generic
// ones among them.
func (analyzer *Analyzer) startsOf(current *shimchecker.Type) (numberSet, []retyping) {
	known := analyzer.fitted(current)
	if known.before == nil {
		known.before = analyzer.eachRetyping(func(assertion retyping) bool {
			return analyzer.canStart(current, assertion)
		})
		known.generic = analyzer.genericStarts(current)
	}

	return known.before, known.generic
}

func (analyzer *Analyzer) genericStarts(current *shimchecker.Type) []retyping {
	var starts []retyping

	for _, assertion := range analyzer.memberIndex().retyped {
		if assertion.isGeneric() && analyzer.canStart(current, assertion) {
			starts = append(starts, assertion)
		}
	}

	return starts
}

func (analyzer *Analyzer) canStart(current *shimchecker.Type, assertion retyping) bool {
	return current == assertion.from || !assertion.literal && analyzer.canBeOneObject(current, assertion.from)
}

// endsIn are the assertions whose type fits another type. The one of a generic assertion
// depends on the object, too, and is not among them.
func (analyzer *Analyzer) endsIn(current *shimchecker.Type) numberSet {
	known := analyzer.fitted(current)
	if known.after == nil {
		known.after = analyzer.eachRetyping(func(assertion retyping) bool {
			return !assertion.isGeneric() && analyzer.isAccepted(assertion.to, current)
		})
	}

	return known.after
}

// eachRetyping are the numbers of the assertions for which something holds.
func (analyzer *Analyzer) eachRetyping(holds func(assertion retyping) bool) numberSet {
	retyped := analyzer.memberIndex().retyped
	numbers := make(numberSet, (len(retyped)+bits.UintSize)/bits.UintSize)

	for number, assertion := range retyped {
		if holds(assertion) {
			numbers[number/bits.UintSize] |= bits.RotateLeft(settings.LowestBit, number%bits.UintSize)
		}
	}

	return numbers
}

// numberSet is a set of numbers with one bit for each. A project compares many pairs of types,
// and one operation asks about all the numbers of a word.
type numberSet []uint

// meets reports whether two sets of the same size have a number in common.
func (numbers numberSet) meets(others numberSet) bool {
	for word, bitsOfWord := range numbers {
		if bitsOfWord&others[word] != settings.EmptyLength {
			return true
		}
	}

	return false
}

// isGeneric reports whether an assertion changes the type of a type parameter (targetFor).
func (assertion retyping) isGeneric() bool {
	return assertion.from.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags
}

// shownType is a type, or what a type parameter or a conditional type extends, or nil
// when it does not show what its values are.
func (analyzer *Analyzer) shownType(current *shimchecker.Type) *shimchecker.Type {
	if !hidesObject(current) {
		return analyzer.withConstraints(current)
	}

	if current == nil || current.Flags()&shimchecker.TypeFlagsInstantiable == noFlags {
		return nil
	}

	constraint := analyzer.checker.GetBaseConstraintOfType(current)
	if hidesObject(constraint) {
		return nil
	}

	return constraint
}
