package analyze

import (
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valuePlace says which values of a container a question is about.
type valuePlace string

// The places that have no name of their own. A field, and an element at a number that the code names,
// has its name. No name of a program begins with this character.
const (
	// placePrefix starts every one of them.
	placePrefix = "\x00"
	// elementPlace are all elements of a list or of a Set.
	elementPlace valuePlace = "\x00element"
	// everyFieldPlace are the values of all fields.
	everyFieldPlace valuePlace = "\x00member"
	// fieldNamePlace are the names of all fields, and mapKeyPlace and mapResultPlace what a Map holds.
	fieldNamePlace valuePlace = "\x00names"
	mapKeyPlace    valuePlace = "\x00keys"
	mapResultPlace valuePlace = "\x00results"
)

// isElement reports whether a place is one of an element of a list.
func (place valuePlace) isElement() bool { return place == elementPlace || isNumberName(string(place)) }

// isNamed reports whether a place is a field with a name.
func (place valuePlace) isNamed() bool {
	return !place.isElement() && !strings.HasPrefix(string(place), placePrefix)
}

// valueStep is one step from a value to a part of it: over a single place, or, when it is repeated, one
// or more times over any of its places in any order. A graph such as node.edges[0].edges[0] has no
// longest path, so a place that comes back joins the steps between into one. The path then leads to
// more values than the program reads, never to fewer.
type valueStep struct {
	places     []valuePlace
	isRepeated bool
}

// valuePath leads from a value to a part of it: the first step is one of the value itself.
type valuePath []valueStep

// behind is the path that goes over a place first.
func (path valuePath) behind(place valuePlace) valuePath {
	last := slices.IndexFunc(path, func(step valueStep) bool { return slices.Contains(step.places, place) })
	joined := valueStep{places: []valuePlace{place}, isRepeated: last >= settings.FirstElement}

	for _, step := range path[:last+singleMember] {
		joined.places = append(joined.places, step.places...)
	}

	slices.Sort(joined.places)
	joined.places = slices.Compact(joined.places)

	return append(valuePath{joined}, path[last+singleMember:]...)
}

// everyFirst reports whether something holds for each place that the path can go over first, with each
// path that can be left behind it.
func (path valuePath) everyFirst(holds func(place valuePlace, rest valuePath) bool) bool {
	first := path[settings.FirstElement]

	return !slices.ContainsFunc(first.places, func(place valuePlace) bool {
		return !holds(place, path[singleMember:]) || first.isRepeated && !holds(place, path)
	})
}

// readsLength reports whether the first step can read how long a list or a text is. This number is the
// only part of either that is no value which something put there.
func (path valuePath) readsLength() bool {
	return slices.Contains(path[settings.FirstElement].places, lengthProperty) ||
		slices.Contains(path[settings.FirstElement].places, everyFieldPlace)
}

// text tells two paths apart.
func (path valuePath) text() string {
	var text strings.Builder

	for _, step := range path {
		for _, place := range step.places {
			text.WriteString(string(place) + "\n")
		}

		if step.isRepeated {
			text.WriteString("+")
		}

		text.WriteString("\n")
	}

	return text.String()
}
