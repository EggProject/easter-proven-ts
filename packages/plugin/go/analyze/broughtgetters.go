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
// settings.MaximumBroughtTypes counts every member as one of them: also the one
// in interface Box<Value> with a member of type Box<Box<Value>>, which gives a
// new type at every step.
func (analyzer *Analyzer) bringsGetters(brought *shimchecker.Type) {
	index := analyzer.effects.members
	open := []*shimchecker.Type{brought}

	for len(open) > settings.EmptyLength && !index.bringsAll {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		index.bringsUnknown = index.bringsUnknown || current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags

		if index.searched[current] || hidesObject(current) || !analyzer.isReferenceType(current) {
			continue
		}

		index.searched[current] = true

		parts := analyzer.broughtValues(current)
		index.broughtParts += len(parts)

		analyzer.countParts(current)

		index.bringsAll = len(index.searched) > settings.MaximumBroughtTypes ||
			index.broughtParts > settings.MaximumBroughtParts

		open = append(open, parts...)
	}
}

// countParts adds the parts of a type to the size of the search, each type
// once: its members, the types of a union or of a template, the length of a
// text, and the type arguments with their own parts. An argument that is longer
// at every step is counted here, because the search visits none that is no
// object, and none of an alias.
func (analyzer *Analyzer) countParts(current *shimchecker.Type) {
	index := analyzer.effects.members
	if index.counted[current] || index.broughtParts > settings.MaximumBroughtParts {
		return
	}

	index.counted[current] = true

	parts := slices.Concat(analyzer.typeArguments(current), current.Alias().TypeArguments())
	if current.Flags()&(shimchecker.TypeFlagsUnionOrIntersection|shimchecker.TypeFlagsTemplateLiteral) != noFlags {
		parts = append(parts, current.Types()...)
	}

	index.broughtParts += incrementStep + len(parts) + lengthOfTexts(current)/settings.CharactersOfAPart

	for _, part := range parts {
		analyzer.countParts(part)
	}
}

// lengthOfTexts is the number of characters in the type of a text or of a
// template.
func lengthOfTexts(current *shimchecker.Type) int {
	if current.Flags()&shimchecker.TypeFlagsTemplateLiteral != noFlags {
		length := settings.EmptyLength
		for _, text := range current.AsTemplateLiteralType().Texts() {
			length += len(text)
		}

		return length
	}

	if current.Flags()&shimchecker.TypeFlagsStringLiteral != noFlags {
		return len(current.AsLiteralType().String())
	}

	return settings.EmptyLength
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

	parts = append(parts, analyzer.broughtUnderKeys(current)...)

	for _, property := range analyzer.broughtProperties(current) {
		part := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)
		if !analyzer.isCallableType(part) {
			index.brought[property.Name()] = append(index.brought[property.Name()], current)
		}

		parts = append(parts, part)
	}

	return parts
}

// broughtUnderKeys records the members that the index signatures of a type show,
// which can have every name, and returns their types.
func (analyzer *Analyzer) broughtUnderKeys(current *shimchecker.Type) []*shimchecker.Type {
	index := analyzer.effects.members
	signatures := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)
	parts := make([]*shimchecker.Type, settings.EmptyLength, len(signatures))

	for _, indexed := range signatures {
		if !analyzer.isCallableType(indexed.ValueType()) {
			index.brought[anyName] = append(index.brought[anyName], current)
		}

		parts = append(parts, indexed.ValueType())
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
	if !index.sends {
		return false
	}

	receiver := analyzer.checker.GetTypeAtLocation(value)
	if index.bringsUnknown && analyzer.hidesType(value) {
		return true
	}

	if index.bringsAll {
		return analyzer.isReferenceType(receiver) && !analyzer.isArrayLike(receiver)
	}

	// A member that an index signature shows can have every name.
	return analyzer.isReferenceType(receiver) && slices.ContainsFunc(
		slices.Concat(index.brought[name], index.brought[anyName]),
		func(owner *shimchecker.Type) bool { return analyzer.fits(owner, receiver) })
}

// readsBrought reports whether reading every member of a value can read one of
// such an object.
func (analyzer *Analyzer) readsBrought(value *shimast.Node) bool {
	index := analyzer.memberIndex()

	if !index.sends {
		return false
	}

	if index.bringsUnknown && analyzer.hidesType(spreadValue(value)) {
		return true
	}

	receiver := analyzer.checker.GetTypeAtLocation(spreadValue(value))
	if !index.bringsAll && len(index.brought) == settings.EmptyLength || !analyzer.isReferenceType(receiver) ||
		analyzer.isArrayLike(receiver) || analyzer.runsNothing(value) {
		return false
	}

	return analyzer.givesBrought(receiver)
}

// givesBrought is standsForBrought, asked once for each type.
func (analyzer *Analyzer) givesBrought(receiver *shimchecker.Type) bool {
	index := analyzer.effects.members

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
		return true
	}

	for _, owners := range index.brought {
		if slices.ContainsFunc(owners, func(owner *shimchecker.Type) bool { return analyzer.fits(owner, receiver) }) {
			return true
		}
	}

	return false
}
