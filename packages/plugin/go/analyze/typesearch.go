package analyze

import (
	"slices"

	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// typeExtent is how much of a type a search has read. A generic type can make a
// new type at every step and never end, such as interface Box<Value> with a
// member of type Box<Box<Value>>. Whether one ends cannot be read from it, so a
// search ends when it has read more than a type of a real project holds, and
// gives the strict answer. Each type counts once, however many ways lead to it.
type typeExtent struct {
	types, parts int
}

func newTypeExtent() *typeExtent {
	return &typeExtent{types: settings.EmptyLength, parts: settings.EmptyLength}
}

// add counts one more type of a size.
func (extent *typeExtent) add(size int) {
	extent.types++
	extent.parts += size
}

// isEndless reports whether the search ends without having read everything.
func (extent *typeExtent) isEndless() bool {
	return extent.types > settings.MaximumSearchedTypes || extent.parts > settings.MaximumSearchedParts
}

// typeSearch is a search in a type that can refer to itself.
type typeSearch struct {
	analyzer *Analyzer
	seen     map[*shimchecker.Type]bool
	extent   *typeExtent
}

func (analyzer *Analyzer) newTypeSearch() *typeSearch {
	return &typeSearch{analyzer: analyzer, seen: map[*shimchecker.Type]bool{}, extent: newTypeExtent()}
}

// enter records a type that has not been seen.
func (search *typeSearch) enter(current *shimchecker.Type) {
	search.seen[current] = true
	search.extent.add(search.analyzer.measure(current))
}

// measure is the size of a type, in parts: its list of type arguments, of the
// types of a union or of a template, and the length of a text, with those of
// the type arguments. What was measured before does not count again. A type that
// is longer at every step takes gigabytes before the search is in the ten
// thousandth one, which the number of types does not show.
func (analyzer *Analyzer) measure(current *shimchecker.Type) int {
	size := settings.EmptyLength
	open := []*shimchecker.Type{current}

	for len(open) > settings.EmptyLength && size <= settings.MaximumSearchedParts {
		next := open[settings.FirstElement]
		open = open[singleArgument:]

		if next == nil || analyzer.measured[next] {
			continue
		}

		analyzer.measured[next] = true

		parts := slices.Concat(analyzer.typeArguments(next), next.Alias().TypeArguments())
		if next.Flags()&(shimchecker.TypeFlagsUnionOrIntersection|shimchecker.TypeFlagsTemplateLiteral) != noFlags {
			parts = append(parts, next.Types()...)
		}

		size += len(parts) + lengthOfTexts(next)/settings.CharactersOfAPart
		open = append(open, parts...)
	}

	return size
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
