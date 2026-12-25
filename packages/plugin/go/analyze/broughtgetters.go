package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A declaration does not show whether a member is a getter: the declaration
// files of TypeScript write { readonly value: number } for one, too. So reading
// a member of an object that code outside the project made can run that code,
// and it can run every function and change every object the project gave it. A
// type the project declares can stand for such an object, because TypeScript
// compares types by their structure (fits). An element of an array counts as a
// value: a getter in its place needs Object.defineProperty on an array.

// collectBrought records the type of what a call of code outside the project
// gives, and whether that code gets an object of the project.
func (analyzer *Analyzer) collectBrought(call *shimast.Node) {
	index := analyzer.effects.members

	if analyzer.declaredInStandardLibrary(call) {
		return
	}

	index.sends = index.sends || slices.ContainsFunc(writtenValues(call), analyzer.canBeObject)
	analyzer.bringsGetters(analyzer.checker.GetTypeAtLocation(call))
}

// bringsGetters records the members of a type, and of the types of its parts,
// that are declared outside the project. A search that does not end within
// settings.MaximumBroughtTypes counts every member as one of them.
func (analyzer *Analyzer) bringsGetters(brought *shimchecker.Type) {
	index := analyzer.effects.members
	open := []*shimchecker.Type{brought}

	for len(open) > settings.EmptyLength && !index.bringsAll {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		if index.readsBrought[current] || hidesObject(current) || !analyzer.isReferenceType(current) {
			continue
		}

		index.readsBrought[current] = true
		index.bringsAll = len(index.readsBrought) > settings.MaximumBroughtTypes

		open = append(open, analyzer.broughtValues(current)...)
	}
}

// broughtValues records the members of one type, and returns the types of its
// parts.
func (analyzer *Analyzer) broughtValues(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return current.Types()
	}

	index := analyzer.effects.members

	parts := slices.Clone(analyzer.typeArguments(current))
	if analyzer.isArrayLike(current) {
		// The elements of an array are values: useState gives a tuple.
		return parts
	}

	for _, property := range analyzer.broughtProperties(current) {
		part := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)
		if !analyzer.isCallableType(part) {
			index.brought[property.Name()] = append(index.brought[property.Name()], current)
		}

		parts = append(parts, part)
	}

	return parts
}

// broughtProperties are the members of a type that neither the standard library
// nor the project declares.
func (analyzer *Analyzer) broughtProperties(current *shimchecker.Type) []*shimast.Symbol {
	properties := slices.Clone(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current))

	return slices.DeleteFunc(properties, func(property *shimast.Symbol) bool {
		return isDeclaredByStandard(property) ||
			property.ValueDeclaration() != nil && !analyzer.comesFromOutside(property)
	})
}

// isBrought reports whether a member of a value can be one of an object that
// code outside the project made.
func (analyzer *Analyzer) isBrought(value *shimast.Node, name string) bool {
	index := analyzer.memberIndex()
	if !index.sends || !index.bringsAll && len(index.brought[name]) == settings.EmptyLength {
		return false
	}

	receiver := analyzer.checker.GetTypeAtLocation(value)

	if index.bringsAll {
		return analyzer.isReferenceType(receiver) && analyzer.hasUnknownMember(receiver, func(member string) bool {
			return member == name
		})
	}

	return analyzer.isReferenceType(receiver) && slices.ContainsFunc(index.brought[name],
		func(owner *shimchecker.Type) bool { return analyzer.fits(owner, receiver) })
}

// hasUnknownMember reports whether code outside the project can have made a
// member of a type whose name fits, after the search for these types has ended:
// every one can be, except those of an array and of the standard library.
func (analyzer *Analyzer) hasUnknownMember(receiver *shimchecker.Type, fits func(name string) bool) bool {
	if analyzer.isArrayLike(receiver) {
		return false
	}

	named := slices.DeleteFunc(
		slices.Clone(shimchecker.Checker_getPropertiesOfType(analyzer.checker, receiver)),
		func(property *shimast.Symbol) bool { return !fits(property.Name()) })

	return len(named) == settings.EmptyLength || !all(named, isDeclaredByStandard)
}

// readsBrought reports whether reading every member of a value can read one of
// such an object.
func (analyzer *Analyzer) readsBrought(value *shimast.Node) bool {
	index := analyzer.memberIndex()

	receiver := analyzer.checker.GetTypeAtLocation(spreadValue(value))
	if !index.sends || !index.bringsAll && len(index.brought) == settings.EmptyLength ||
		!analyzer.isReferenceType(receiver) || analyzer.isArrayLike(receiver) || analyzer.runsNothing(value) {
		return false
	}

	known, found := index.readsBrought[receiver]
	if !found {
		known = analyzer.standsForBrought(receiver)
		index.readsBrought[receiver] = known
	}

	return known
}

// standsForBrought reports whether a value of a type can be an object that code
// outside the project made.
func (analyzer *Analyzer) standsForBrought(receiver *shimchecker.Type) bool {
	index := analyzer.effects.members
	if index.bringsAll {
		return analyzer.hasUnknownMember(receiver, func(string) bool { return true })
	}

	for _, owners := range index.brought {
		if slices.ContainsFunc(owners, func(owner *shimchecker.Type) bool { return analyzer.fits(owner, receiver) }) {
			return true
		}
	}

	return false
}
