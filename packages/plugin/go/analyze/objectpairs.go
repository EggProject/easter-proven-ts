package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// What a function that nobody can name does to a value is decided by the objects in the
// types of its parameters and those in the type of the value. A type that names others has
// all of their objects in it too, so the same two objects meet in many questions. Each two
// are compared once, and a question only looks their answers up.

// objectPairs remembers what is known about two object types: one that a function
// reaches, and one in a value.
type objectPairs struct {
	reached *objectNumbers
	valued  *objectNumbers
	// answers has a row for each object in a value, and in it a place for each object that
	// a function reaches.
	answers [][]pairAnswer
}

// pairAnswer is what is known about two object types, a set of the answers below.
type pairAnswer uint8

const noAnswer pairAnswer = 0

const (
	// sameAsked is set when it is known whether one object can have both types, and
	// oneObject when it can.
	sameAsked pairAnswer = 1 << iota
	oneObject
	// breakAsked is set when it is known what a write through the shown fields breaks.
	breakAsked
	// breaksFitting is set when it breaks a condition in a value that has the fields of both
	// types, and breaksOther when it does in every other one.
	breaksFitting
	breaksOther
	// unseenAsked is set when it is known what a write through a field that a shape leaves
	// out breaks, and unseenBroken when it breaks a condition.
	unseenAsked
	unseenBroken
)

// objectNumbers counts types, and remembers the objects in each of them.
type objectNumbers struct {
	shapes  []*shape
	numbers map[*shape]int
	inside  map[*shape][]int
	// parts has the types that a type is made of, nil until they are asked for, and walks
	// the last walk that met it.
	parts [][]int
	walks []int
	walk  int
}

func newObjectPairs() *objectPairs {
	return &objectPairs{reached: newObjectNumbers(), valued: newObjectNumbers(), answers: nil}
}

func newObjectNumbers() *objectNumbers {
	return &objectNumbers{
		shapes: nil, numbers: map[*shape]int{}, inside: map[*shape][]int{}, parts: nil, walks: nil,
		walk: settings.EmptyLength,
	}
}

// in are the numbers of the objects that a value of a type can hold (objectsIn).
func (objects *objectNumbers) in(declared *shape) []int {
	known, found := objects.inside[declared]
	if !found {
		objects.walk++
		known = objects.meet(nil, objects.numberOf(declared))
		objects.inside[declared] = known
	}

	return known
}

// meet adds the objects in a type to the ones that this walk found before.
func (objects *objectNumbers) meet(found []int, number int) []int {
	current := objects.shapes[number]
	if objects.walks[number] == objects.walk || holdsNoObject(current) {
		return found
	}

	objects.walks[number] = objects.walk

	if current.kind != shapeUnion && current.kind != shapeIntersection {
		found = append(found, number)
	}

	for _, inner := range objects.partsOf(number) {
		found = objects.meet(found, inner)
	}

	return found
}

// partsOf are the numbers of the types that a type is made of.
func (objects *objectNumbers) partsOf(number int) []int {
	if objects.parts[number] == nil {
		written := partsOfShape(objects.shapes[number])

		parts := make([]int, settings.EmptyLength, len(written))
		for _, inner := range written {
			parts = append(parts, objects.numberOf(inner))
		}

		objects.parts[number] = parts
	}

	return objects.parts[number]
}

func (objects *objectNumbers) numberOf(current *shape) int {
	number, found := objects.numbers[current]
	if !found {
		number = len(objects.shapes)
		objects.shapes = append(objects.shapes, current)
		objects.parts = append(objects.parts, nil)
		objects.walks = append(objects.walks, settings.EmptyLength)
		objects.numbers[current] = number
	}

	return number
}

// objectPair is an object that a function reaches and one in a value, by their numbers.
type objectPair struct {
	target int
	source int
}

// at is the place for the answers about two objects.
func (pairs *objectPairs) at(asked objectPair) *pairAnswer {
	target, source := asked.target, asked.source

	for source >= len(pairs.answers) {
		pairs.answers = append(pairs.answers, nil)
	}

	if row := pairs.answers[source]; target >= len(row) {
		pairs.answers[source] = append(row, make([]pairAnswer, len(pairs.reached.shapes)-len(row))...)
	}

	return &pairs.answers[source][target]
}

// reachedValue is a value of a type, for the question what functions do to it.
type reachedValue struct {
	analyzer *Analyzer
	declared *shape
	// inner is the type without undefined, and objects are the ones in it.
	inner   *shape
	fitting map[*shape]bool
	objects []int
	// answers has a place for each object that a function reaches, for every object in the
	// value together. breaksOther is the only one of its kind that is set in it.
	answers []pairAnswer
}

func (analyzer *Analyzer) reachedValue(declared *shape) *reachedValue {
	result := &reachedValue{
		analyzer: analyzer, declared: declared, inner: nil, objects: nil,
		answers: nil, fitting: map[*shape]bool{},
	}

	if declared != nil {
		result.inner, _ = optionalInner(declared)
		result.objects = analyzer.objectPairs.valued.in(declared)
	}

	return result
}

// isReachedBy reports whether an object that the value is, or holds, can be one that a
// function reaches through another type.
func (value *reachedValue) isReachedBy(through *shape) bool {
	return through == nil || value.declared == nil || value.isAny(through, sameAsked, oneObject, value.isSame)
}

// isBrokenBy reports whether a write through a type breaks a condition of the value.
func (value *reachedValue) isBrokenBy(through *shape) bool {
	if through == nil || value.declared == nil {
		return !value.analyzer.canShare(through, value.declared, value.declared)
	}

	return value.isAny(through, breakAsked, breaksOther, value.isBrokenIn) ||
		value.isAny(through, unseenAsked, unseenBroken, value.isBrokenUnseen)
}

// isAny reports whether something holds for an object that a function reaches through a
// type and for one in the value. The answers are those of the objects it reaches: asked is
// set in one when it is known, and yes when it holds.
func (value *reachedValue) isAny(
	through *shape, asked, yes pairAnswer, holds func(asked objectPair) bool,
) bool {
	reached := value.analyzer.objectPairs.reached

	return slices.ContainsFunc(reached.in(through), func(target int) bool {
		if missing := len(reached.shapes) - len(value.answers); target >= len(value.answers) {
			value.answers = append(value.answers, make([]pairAnswer, missing)...)
		}

		if value.answers[target]&asked == noAnswer && value.holdsIn(target, holds) {
			value.answers[target] |= yes
		}

		value.answers[target] |= asked

		return value.answers[target]&yes != noAnswer
	})
}

// holdsIn reports whether something holds for an object that a function reaches and for one
// in the value.
func (value *reachedValue) holdsIn(target int, holds func(asked objectPair) bool) bool {
	return slices.ContainsFunc(value.objects, func(source int) bool {
		return holds(objectPair{target: target, source: source})
	})
}

// isSame reports whether one object can have both types.
func (value *reachedValue) isSame(asked objectPair) bool {
	pairs := value.analyzer.objectPairs

	answer := pairs.at(asked)
	if *answer&sameAsked == noAnswer {
		written, relied := pairs.reached.shapes[asked.target], pairs.valued.shapes[asked.source]

		*answer |= sameAsked
		if value.analyzer.canBeSame(written, relied) || value.analyzer.haveCommonObject(written, relied) {
			*answer |= oneObject
		}
	}

	return *answer&oneObject != noAnswer
}

// isBrokenIn reports whether a write to an object of one type breaks a condition of one in
// the value, or a write through the value one that the function relies on.
func (value *reachedValue) isBrokenIn(asked objectPair) bool {
	pairs := value.analyzer.objectPairs
	written, relied := pairs.reached.shapes[asked.target], pairs.valued.shapes[asked.source]

	answer := pairs.at(asked)
	if *answer&breakAsked == noAnswer {
		*answer |= value.analyzer.breaksInPair(written, relied)
	}

	// Only when the two answers differ, it matters whether the value fits both types.
	if breaks := *answer & (breaksFitting | breaksOther); breaks != breaksFitting && breaks != breaksOther {
		return breaks != noAnswer
	}

	// The value has few types, and a function reaches many.
	if value.fits(relied) && value.fits(written) {
		return *answer&breaksFitting != noAnswer
	}

	return *answer&breaksOther != noAnswer
}

// isBrokenUnseen is isBrokenIn for the fields that the shape of a type leaves out.
func (value *reachedValue) isBrokenUnseen(asked objectPair) bool {
	return value.analyzer.breaksUnseenPart(asked)
}

func (value *reachedValue) fits(asked *shape) bool {
	return remembered(value.fitting, asked, func() bool { return fits(value.inner, asked) })
}

// breaksInPair is what a write through one of two object types breaks in the other one
// (breaksAs).
func (analyzer *Analyzer) breaksInPair(written, relied *shape) pairAnswer {
	if analyzer.breaksHidden(written, relied) {
		return breakAsked | breaksFitting | breaksOther
	}

	answer := breakAsked
	if analyzer.breaksTogether(true, written, relied) || analyzer.breaksTogether(true, relied, written) {
		answer |= breaksFitting
	}

	if analyzer.breaksTogether(false, written, relied) || analyzer.breaksTogether(false, relied, written) {
		answer |= breaksOther
	}

	return answer
}

// breaksHidden reports whether a write through one type breaks a condition of another when
// each of the two asks for a field that the other one does not show. An object can have all
// of them, and the type of a callback can hide the ones that its function asks for.
func (analyzer *Analyzer) breaksHidden(target, source *shape) bool {
	// The fields that the two share are cheap to compare, the types of the project are not.
	return analyzer.breaksShared(target, source) && analyzer.haveCommonObject(target, source)
}

// remembered gives the answer to a question that was asked before, or asks it.
func remembered[Question comparable](answers map[Question]bool, asked Question, ask func() bool) bool {
	known, found := answers[asked]
	if !found {
		known = ask()
		answers[asked] = known
	}

	return known
}
