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
	// seen are the types the search has entered, and measured those whose parts it
	// has counted.
	seen, measured map[*shimchecker.Type]bool
	parts          int
	// deep is whether type arguments went further into one another than
	// settings.MaximumTypeDepth.
	deep bool
}

func (analyzer *Analyzer) newTypeSearch() *typeSearch {
	return &typeSearch{
		analyzer: analyzer, seen: map[*shimchecker.Type]bool{}, measured: map[*shimchecker.Type]bool{},
		parts: settings.EmptyLength, deep: false,
	}
}

// isEndless reports whether the search ends without having read everything.
func (search *typeSearch) isEndless() bool {
	return search.deep || len(search.seen) > settings.MaximumSearchedTypes ||
		search.parts > settings.MaximumSearchedParts
}

// enter records a type, and counts its parts: its list of type arguments, of the
// types of a union or of a template, and the length of a text, with those of
// the type arguments. A type that is longer at every step takes gigabytes before
// the search is in the ten thousandth one, which the number of types does not
// show.
func (search *typeSearch) enter(current *shimchecker.Type) {
	if search.seen[current] {
		return
	}

	search.seen[current] = true
	search.deep = search.deep || search.analyzer.depth(current) > settings.MaximumTypeDepth
	open := []*shimchecker.Type{current}

	for len(open) > settings.EmptyLength && !search.isEndless() {
		next := open[settings.FirstElement]
		open = open[singleArgument:]

		if next == nil || search.measured[next] {
			continue
		}

		search.measured[next] = true

		parts := search.analyzer.partsOfType(next)
		search.parts += len(parts) + lengthOfTexts(next)/settings.CharactersOfAPart
		open = append(open, parts...)
	}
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

// depth is how many types stand in one another in the parts of a type: two for
// Box<Box<string>>. A type that is a part of itself does not count again.
func (analyzer *Analyzer) depth(current *shimchecker.Type) int {
	if current == nil {
		return settings.EmptyLength
	}

	known, found := analyzer.depths[current]
	if found {
		return known
	}

	analyzer.depths[current] = settings.EmptyLength

	deepest := settings.EmptyLength
	for _, part := range analyzer.partsOfType(current) {
		deepest = max(deepest, analyzer.depth(part)+incrementStep)
	}

	analyzer.depths[current] = deepest

	return deepest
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
