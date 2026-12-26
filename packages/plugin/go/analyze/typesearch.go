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

// measure counts the parts of a type: its list of type arguments, of the types
// of a union or of a template, and the length of a text, with those of the type
// arguments. A type that is longer at every step takes gigabytes before the
// search is in the ten thousandth one, which the number of types does not show.
// It returns how many types stand in one another in the type. The parts of one
// type can have no end themselves, as in type Nest<Value> = Nest<Value[]>[], so
// level counts the types around it. A type inside of itself does not count again.
func (search *typeSearch) measure(current *shimchecker.Type, level int) int {
	known, found := search.measured[current]
	if found || current == nil || search.isEndless() {
		return known
	}

	search.measured[current] = settings.EmptyLength
	parts := search.analyzer.partsOfType(current)
	search.parts += len(parts) + lengthOfTexts(current)/settings.CharactersOfAPart
	search.deep = level > settings.MaximumTypeDepth

	deepest := settings.EmptyLength
	for _, part := range parts {
		deepest = max(deepest, search.measure(part, level+incrementStep)+incrementStep)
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

// partsOfType are the types that a type is written with: its type arguments, and
// the types of a union or of a template.
func (analyzer *Analyzer) partsOfType(current *shimchecker.Type) []*shimchecker.Type {
	parts := slices.Concat(analyzer.typeArguments(current), current.Alias().TypeArguments())
	if current.Flags()&(shimchecker.TypeFlagsUnionOrIntersection|shimchecker.TypeFlagsTemplateLiteral) != noFlags {
		parts = append(parts, current.Types()...)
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
