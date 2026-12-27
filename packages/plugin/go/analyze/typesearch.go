package analyze

import (
	"slices"

	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// typeSearch is a search in a type. A generic type can make a new type at every
// step and never end, such as interface Box<Value> with a member of type
// Box<Box<Value>>. Whether one ends cannot be read from its declaration, so a
// search ends when it meets more than a type of a real project holds, and gives
// the strict answer. Each type counts once, however many ways lead to it, and a
// search does not depend on the ones before it.
type typeSearch struct {
	analyzer *Analyzer
	seen     map[*shimchecker.Type]bool
	// measured are the types whose parts the search has counted, with the number of
	// types that stand in one another in them: two for Box<Box<string>>.
	measured map[*shimchecker.Type]int
	parts    int
	// deep is whether type arguments went further into one another than
	// settings.MaximumTypeDepth.
	deep bool
}

func (analyzer *Analyzer) newTypeSearch() *typeSearch {
	return &typeSearch{
		analyzer: analyzer, seen: map[*shimchecker.Type]bool{}, measured: map[*shimchecker.Type]int{},
		parts: settings.EmptyLength, deep: false,
	}
}

// isEndless reports whether the search ends without having read everything.
func (search *typeSearch) isEndless() bool {
	return search.deep || len(search.seen) > settings.MaximumSearchedTypes ||
		search.parts > settings.MaximumSearchedParts
}

// enter records a type and measures it.
func (search *typeSearch) enter(current *shimchecker.Type) {
	if !search.seen[current] {
		search.seen[current] = true
		search.measure(current, settings.EmptyLength)
	}
}

// leaves reports whether the search does not go into a type, because it is no
// object or was entered before.
func (search *typeSearch) leaves(current *shimchecker.Type) bool {
	return search.seen[current] || search.isNoObject(current)
}

// isNoObject reports whether no value of a type is an object. It measures such a
// type, because a text can be twice as long at every step.
func (search *typeSearch) isNoObject(current *shimchecker.Type) bool {
	if search.analyzer.isReferenceType(current) {
		return false
	}

	search.measure(current, settings.EmptyLength)

	return true
}

// measure counts the parts of a type: its list of type arguments, of the types
// of a union or of a template, and the length of each text among them. A type
// that is longer at every step takes gigabytes before the search is in the ten
// thousandth one, which the number of types does not show. It returns how many
// types stand in one another in the type. The parts of one type can have no end
// themselves, as in type Nest<Value> = Nest<Value[]>[], so level counts the
// types around it. A type inside of itself does not count again.
func (search *typeSearch) measure(current *shimchecker.Type, level int) int {
	known, found := search.measured[current]
	if found || current == nil || search.isEndless() {
		return known
	}

	search.measured[current] = settings.EmptyLength

	parts := search.analyzer.partsOfType(current)
	if level > settings.EmptyLength {
		// Of a type that a search enters, the search asks for the members it needs.
		parts = append(parts, search.analyzer.writtenParts(current)...)
	}

	search.parts += len(parts) + lengthOfTexts(current)/settings.CharactersOfAPart
	search.deep = level > settings.MaximumTypeDepth

	// A union is no further level: it stands beside the types in it.
	step := incrementStep
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		step = settings.EmptyLength
	}

	deepest := settings.EmptyLength
	for _, part := range parts {
		deepest = max(deepest, search.measure(part, level+step)+step)
	}

	search.measured[current] = deepest
	search.deep = search.deep || deepest > settings.MaximumTypeDepth

	return deepest
}

// enterAll records the types that have some forms.
func (search *typeSearch) enterAll(forms *typeForms) {
	if forms == nil {
		return
	}

	for _, current := range forms.types {
		search.enter(current)
	}
}

// partsOfType are the types that a type is written with: the types of a union or of
// a template, and its type arguments. The arguments of an alias stand first: a longer
// text among them ends the search before it asks for the next type.
func (analyzer *Analyzer) partsOfType(current *shimchecker.Type) []*shimchecker.Type {
	const listed = shimchecker.TypeFlagsUnionOrIntersection | shimchecker.TypeFlagsTemplateLiteral

	parts := slices.Concat(current.Alias().TypeArguments(), analyzer.typeArguments(current))
	if current.Flags()&listed != noFlags {
		parts = append(parts, current.Types()...)
	}

	return parts
}

// writtenParts are the types inside of an object type or a function type that is
// written in a generic one, such as { inner: Value }: of its members, and of what it
// gets and returns. TypeScript makes each of them when it is asked for.
func (analyzer *Analyzer) writtenParts(current *shimchecker.Type) []*shimchecker.Type {
	const written = shimchecker.ObjectFlagsAnonymous | shimchecker.ObjectFlagsInstantiated

	if current.Flags()&shimchecker.TypeFlagsObject == noFlags || current.ObjectFlags()&written != written {
		return nil
	}

	symbols := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	parts := make([]*shimchecker.Type, settings.EmptyLength, len(symbols))

	for _, signature := range analyzer.callSignatures(current) {
		parts = append(parts, shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
		symbols = slices.Concat(symbols, signature.Parameters())
	}

	for _, symbol := range symbols {
		parts = append(parts, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
	}

	return parts
}

// typePair is a question about two types.
type typePair struct{ first, second *shimchecker.Type }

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
