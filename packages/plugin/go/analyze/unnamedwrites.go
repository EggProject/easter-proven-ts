package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function that is put into an object under a name that is not known
// (handlers[name] = handler, Object.fromEntries(entries)) can be behind every
// member of that object, and of no other one. A key that is a text is no symbol
// (ECMAScript, Object Type), so no loop runs such a function as an iterator.

// holderOfUnnamed is the type of the object an expression gives, or nil when it
// can be an object of the library or its type does not show it.
func (analyzer *Analyzer) holderOfUnnamed(object *shimast.Node) *shimchecker.Type {
	current := analyzer.checker.GetTypeAtLocation(object)
	if hidesObject(current) || analyzer.isPlacedIn(object) {
		return nil
	}

	return current
}

// fromLibrary reports whether an object of the standard library can have a type.
// TypeScript accepts no object of a class or an interface for a dictionary, so only an
// assertion or a value of the type any gives one that type.
func (analyzer *Analyzer) fromLibrary(into *shimchecker.Type) bool {
	return analyzer.isUntyped(into) || analyzer.canBeLibraryObject(into)
}

// canBeLibraryObject is fromLibrary without the values of the type any.
func (analyzer *Analyzer) canBeLibraryObject(into *shimchecker.Type) bool {
	return !analyzer.isDictionary(into) ||
		slices.ContainsFunc(analyzer.memberIndex().retyped, func(assertion retyping) bool {
			return !assertion.literal && !analyzer.isDictionary(assertion.from) &&
				analyzer.isAccepted(assertion.to, into)
		})
}

// isDictionary reports whether a type shows its values under every text and none of them
// has the type any. The interfaces of the standard library that do so are none.
func (analyzer *Analyzer) isDictionary(current *shimchecker.Type) bool {
	if current.ObjectFlags()&shimchecker.ObjectFlagsMapped == noFlags && inStandardLibrary(current.Symbol()) {
		return false
	}

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		if indexed.KeyType().Flags()&shimchecker.TypeFlagsString != noFlags &&
			indexed.ValueType().Flags()&shimchecker.TypeFlagsAny == noFlags {
			return true
		}
	}

	return false
}

// isText reports whether a key is a text or a number, whatever type an assertion
// gives it.
func (analyzer *Analyzer) isText(key *shimast.Node) bool {
	return analyzer.isTextType(analyzer.checker.GetTypeAtLocation(skipOuter(key)))
}

func (analyzer *Analyzer) isTextType(current *shimchecker.Type) bool {
	const texts = shimchecker.TypeFlagsStringLike | shimchecker.TypeFlagsNumberLike

	current = analyzer.shownType(current)

	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), analyzer.isTextType)
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.isTextType)
	default:
		return current.Flags()&texts != noFlags
	}
}

// keysAreTexts reports whether Object.fromEntries gets only texts as keys.
func (analyzer *Analyzer) keysAreTexts(arguments []*shimast.Node) bool {
	if len(arguments) != singleArgument {
		return false
	}

	entries := analyzer.checker.GetTypeAtLocation(skipOuter(arguments[settings.FirstElement]))
	if entries == nil || !shimchecker.Checker_isArrayType(analyzer.checker, entries) {
		return false
	}

	entry := analyzer.typeArguments(entries)[settings.FirstElement]
	if !shimchecker.IsTupleType(entry) {
		return false
	}

	parts := analyzer.typeArguments(entry)

	return len(parts) > settings.EmptyLength && analyzer.isTextType(parts[settings.FirstElement])
}

// hasUnnamed reports whether the project puts a function into an object of a known
// type under an unknown name.
func (index *memberIndex) hasUnnamed(kind memberKind) bool {
	return slices.ContainsFunc(index.functions[memberKey{name: anyName, kind: kind}],
		func(member memberFunction) bool { return member.unnamed })
}

// runsUnderSymbol reports whether the language finds the functions of a kind of run
// only under a symbol. The steps of an iterator have texts as names, but only a
// function under a symbol gives an iterator of the project.
func (index *memberIndex) runsUnderSymbol(kind memberKind) bool {
	switch kind &^ onlyPlaced {
	case iteratorMember, instanceMember:
		return true
	case nextMember:
		return !index.givesIterators()
	default:
		return false
	}
}

// givesIterators reports whether the project has a function that can be behind
// Symbol.iterator.
func (index *memberIndex) givesIterators() bool {
	return slices.ContainsFunc(index.callable(append(iteratorNames(), anyName)...),
		func(member memberFunction) bool { return !member.text })
}

// canHaveUnnamed reports whether a member with a name, of an object that has the type
// of the receiver, can be a function that was put into an object under an unknown
// name.
func (analyzer *Analyzer) canHaveUnnamed(member memberFunction, name string, receiver *shimchecker.Type) bool {
	switch {
	case member.text && strings.HasPrefix(name, symbolNameSign):
		return false
	case !member.unnamed || member.into == nil:
		return true
	default:
		return analyzer.canBeUnderType(member.into, receiver)
	}
}

// retyping is an assertion from one type to another that TypeScript does not accept
// without it, or a copy of the members of one object into another one.
type retyping struct {
	from *shimchecker.Type
	to   *shimchecker.Type
	// literal is set for an object that is written where the assertion stands: it had
	// no other type before.
	literal bool
}

// typePair is a question of canBeUnderType.
type typePair struct {
	made *shimchecker.Type
	seen *shimchecker.Type
}

// canBeUnderType reports whether an object that has one type where the project
// writes into it can have another type somewhere else: TypeScript accepts one for
// the other, an assertion or a copy gives its members to another object, or a type
// predicate or the type any hides what it is.
func (analyzer *Analyzer) canBeUnderType(made, seen *shimchecker.Type) bool {
	index := analyzer.memberIndex()

	asked := typePair{made: made, seen: seen}
	if known, found := index.underType[asked]; found {
		return known
	}

	under := index.moves || analyzer.canBeOneObject(made, seen) || analyzer.isUntyped(seen) ||
		analyzer.isRetyped(made, seen) || analyzer.isRetyped(seen, made)
	index.underType[asked] = under

	return under
}

// isUntyped reports whether a value of the type any, or one that a type predicate
// without a proof describes, can stand where a type is asked for.
func (analyzer *Analyzer) isUntyped(seen *shimchecker.Type) bool {
	index := analyzer.memberIndex()
	if known, found := index.untypedAs[seen]; found {
		return known
	}

	untyped := analyzer.isGivenAs(slices.Concat(index.promised, index.untyped()), seen)
	index.untypedAs[seen] = untyped

	return untyped
}

// isGivenAs reports whether a value of one of some types can stand where a type is asked
// for.
func (analyzer *Analyzer) isGivenAs(given []*shimchecker.Type, asked *shimchecker.Type) bool {
	return slices.ContainsFunc(given, func(current *shimchecker.Type) bool {
		return analyzer.checker.IsTypeAssignableTo(current, asked)
	})
}

// isRetyped reports whether an assertion or a copy gives an object of one type, or its
// members, the other one.
func (analyzer *Analyzer) isRetyped(before, after *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.memberIndex().retyped, func(assertion retyping) bool {
		if assertion.literal {
			return before == assertion.from && analyzer.isAccepted(assertion.to, after)
		}

		return analyzer.canBeOneObject(before, assertion.from) &&
			analyzer.isAccepted(analyzer.targetFor(assertion, before), after)
	})
}

// isAccepted reports whether TypeScript accepts a value of a type where the other type
// is asked for, or one of them does not show what it is.
func (analyzer *Analyzer) isAccepted(given, asked *shimchecker.Type) bool {
	given, asked = analyzer.shownType(given), analyzer.shownType(asked)

	return given == nil || asked == nil || analyzer.checker.IsTypeAssignableTo(given, asked)
}

// targetFor is the type that an assertion gives an object of a type. In a function
// with a type parameter (value as Readonly<T>, where value is a T) each call puts the
// type of its object in the place of the parameter.
func (analyzer *Analyzer) targetFor(assertion retyping, object *shimchecker.Type) *shimchecker.Type {
	if object == nil || assertion.from.Flags()&shimchecker.TypeFlagsTypeParameter == noFlags {
		return assertion.to
	}

	return shimchecker.Checker_instantiateType(
		analyzer.checker, assertion.to,
		shimchecker.Checker_newSimpleTypeMapper(assertion.from, analyzer.withConstraints(object)))
}

// withConstraints is a type with what its type parameters extend in their place, so
// that a type such as Record<Key, Value> of a generic class shows its members.
func (analyzer *Analyzer) withConstraints(current *shimchecker.Type) *shimchecker.Type {
	var parameters, constraints []*shimchecker.Type

	for _, argument := range slices.Concat(analyzer.typeArguments(current), current.Alias().TypeArguments()) {
		if argument.Flags()&shimchecker.TypeFlagsTypeParameter == noFlags {
			continue
		}

		if constraint := analyzer.checker.GetBaseConstraintOfType(argument); constraint != nil {
			parameters, constraints = append(parameters, argument), append(constraints, constraint)
		}
	}

	if len(parameters) == settings.EmptyLength {
		return current
	}

	return shimchecker.Checker_instantiateType(
		analyzer.checker, current, shimchecker.Checker_newTypeMapper(parameters, constraints))
}

// canBeOneObject reports whether TypeScript accepts an object of one type as a value
// of the other, or one of them does not show what it is.
func (analyzer *Analyzer) canBeOneObject(first, second *shimchecker.Type) bool {
	return analyzer.isAccepted(first, second) || analyzer.isAccepted(second, first)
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

// collectUntyped are the types that a value of the type any gets where it stands, without
// the values that isText accepts.
func (analyzer *Analyzer) collectUntyped(isText func(node *shimast.Node) bool) []*shimchecker.Type {
	var types []*shimchecker.Type

	seen := map[*shimchecker.Type]bool{}

	analyzer.eachUntyped(isText, func(expected *shimchecker.Type) {
		if expected != nil && !hidesObject(expected) && analyzer.isReferenceType(expected) && !seen[expected] {
			seen[expected] = true

			types = append(types, expected)
		}
	})

	return types
}
