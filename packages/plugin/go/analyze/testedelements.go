package analyze

import (
	"maps"
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A loop that throws or returns for every element that fails a test shows about each element
// of the array that it passed: behind the last iteration, every element had an iteration that
// came to its end. What the end of an iteration says only about its element, and about what
// does not change in the loop, holds for every one.

// testedElements adds what the iterations of a loop show about every element of the array, and
// gives the condition under which the loop came to its end, or nothing.
func (prover *prover) testedElements(current *loop, specification *loopSpecification) []smt.Term {
	if specification.element == nil || specification.length == nil || specification.changes {
		return nil
	}

	element := *specification.element
	places := prover.scalarPlaces(element, map[string]smt.Term{}, element)
	known := prover.knownOfEach(specification.iterated, element)
	tested := slices.DeleteFunc(slices.Clone(current.endPath[min(len(current.entryPath), len(current.endPath)):]),
		func(condition smt.Term) bool {
			return known[condition.Text] || !isAboutElement(condition, places, current.stateStart)
		})

	if len(tested) == settings.EmptyLength || len(places) == settings.EmptyLength {
		return nil
	}

	ended := prover.freshVariable(smt.Boolean)
	current.stateNames[ended.Text] = true

	prover.addQuantified(quantifiedFact{guard: ended, holds: func(other value) (smt.Term, bool) {
		if !isLike(element, other) {
			return smt.BooleanLiteral(false), false
		}

		replaced := smt.SubstituteAll(tested, prover.scalarPlaces(element, map[string]smt.Term{}, other))

		return smt.And(replaced...), true
	}}, prover.readBefore(specification.iterated), "every element behind the "+current.kind+" at "+current.location)

	return []smt.Term{ended}
}

// knownOfEach is what an array says about each of its elements, such as what earlier loops showed:
// the fact of a loop would otherwise hold those of all loops before it.
func (prover *prover) knownOfEach(array *arrayHandle, element value) map[string]bool {
	known := map[string]bool{}
	for _, fact := range quantifiedFacts(prover.snapshotOf(array), element, smt.BooleanLiteral(true)) {
		known[fact.Text] = true
	}

	return known
}

// isAboutElement reports whether a condition mentions an element, and apart from it only what
// was known before a loop.
func isAboutElement(condition smt.Term, element map[string]smt.Term, before int) bool {
	isMentioned := false

	for _, symbol := range smt.Symbols(condition) {
		position, isConstant := constantIndex(symbol)
		_, isPart := element[symbol]
		isMentioned = isMentioned || isPart

		if isConstant && !isPart && position >= before {
			return false
		}
	}

	return isMentioned
}

// isLike reports whether two elements are described in one way.
func isLike(one, other value) bool {
	if one.isScalar() {
		return other.isScalar() && one.term.Sort == other.term.Sort && one.mayBeAbsent() == other.mayBeAbsent()
	}

	return one.object != nil && one.object.isShaped() && other.object != nil && other.object.isShaped()
}

// scalarPlaces are the numbers, texts and booleans that were read of an element, each with the
// same one of another element.
func (prover *prover) scalarPlaces(element value, places map[string]smt.Term, other value) map[string]smt.Term {
	if element.mayBeAbsent() && other.mayBeAbsent() {
		addPlace(places, *element.absent, *other.absent)
	}

	switch {
	case element.isScalar():
		addPlace(places, element.term, other.term)
	case element.object != nil && element.object.isShaped():
		prover.scalarFields(element, places, other)
	default:
	}

	return places
}

// scalarFields are the scalarPlaces of the fields that were read of an object.
func (prover *prover) scalarFields(element value, places map[string]smt.Term, other value) {
	for _, name := range slices.Sorted(maps.Keys(element.object.cache)) {
		read := prover.readField(element.object, name, nil)
		if same := prover.readField(other.object, name, nil); isLike(read, same) {
			prover.scalarPlaces(read, places, same)
		}
	}
}

// addPlace adds the constant that a part is.
func addPlace(places map[string]smt.Term, part, other smt.Term) {
	if _, isConstant := constantIndex(part.Text); isConstant {
		places[part.Text] = other
	}
}
