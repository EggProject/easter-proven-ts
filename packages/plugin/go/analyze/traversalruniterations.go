package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// elementReader gets the elements of a generator that runs: the code that reads it
// runs in place of each yield.
type elementReader struct {
	// read gets an element. Every other end than a normal one leaves the traversal.
	read func(element executedValue) completion
	// outer is the reader of the code that reads, when that is a generator too.
	outer *elementReader
	// left is how the reader left the traversal, and closes says that it did.
	left   completion
	closes bool
}

// each gives every element of an iterable to a function and returns how the
// traversal ended. The place is where the traversal stands in the source.
func (run *execution) each(
	place *shimast.Node,
	iterable executedValue,
	read func(element executedValue) completion,
) completion {
	open := len(run.traversals)
	run.traversals = append(run.traversals, place)

	defer func() { run.traversals = run.traversals[:open] }()

	if iterable.kind == textKind {
		return readText(iterable.text, read)
	}

	if iterable.kind != objectKind {
		return undecided()
	}

	switch object := iterable.object; object.kind {
	case listForm:
		return run.eachElement(object, valuesMethod, read)
	case setForm:
		return run.eachEntry(place, object, valuesMethod, read)
	case mapForm:
		return run.eachEntry(place, object, entriesMethod, read)
	case viewForm:
		return run.eachViewed(place, object, read)
	case generatorForm:
		return run.eachYield(object, read)
	case plainForm:
		return run.eachStep(place, object, read)
	default:
		return undecided()
	}
}

// eachViewed reads an iterator over an array, a Set or a Map, once.
func (run *execution) eachViewed(
	place *shimast.Node,
	iterator *executedObject,
	read func(element executedValue) completion,
) completion {
	if iterator.finished {
		return undecided()
	}

	iterator.finished = true

	if iterator.viewed.is(listForm) {
		return run.eachElement(iterator.viewed.object, iterator.view, read)
	}

	return run.eachEntry(place, iterator.viewed.object, iterator.view, read)
}

func readText(text string, read func(element executedValue) completion) completion {
	for _, character := range text {
		if last := read(textValue(string(character))); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// eachElement reads an array, whose length counts again at each step. The
// position only rises, so no state comes back here.
func (run *execution) eachElement(
	list *executedObject,
	view string,
	read func(element executedValue) completion,
) completion {
	position := settings.FirstElement

	counted := run.count(&position)
	defer counted()

	for ; position < len(list.elements); position++ {
		if !run.countStep(singleStep) {
			return undecided()
		}

		key, element := numberValue(float64(position)), list.elements[position]

		if last := read(viewedElement(view, key, element)); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// count makes a position a part of the state until the returned function runs.
func (run *execution) count(position *int) func() {
	open := len(run.positions)
	run.positions = append(run.positions, func() int { return *position })

	return func() { run.positions = run.positions[:open] }
}

// viewedElement is what an iterator gives for an entry: its key, its content, or
// both.
func viewedElement(view string, key, content executedValue) executedValue {
	switch view {
	case keysMethod:
		return key
	case entriesMethod:
		return listValue([]executedValue{key, content})
	default:
		return content
	}
}

// eachEntry reads a Set or a Map. An entry that is added is read too, also one
// that was taken away before, so a state can come back.
func (run *execution) eachEntry(
	place *shimast.Node,
	collection *executedObject,
	view string,
	read func(element executedValue) completion,
) completion {
	position := settings.FirstElement
	open := len(run.positions)
	run.positions = append(run.positions, func() int { return collection.passed(position) })

	defer func() { run.positions = run.positions[:open] }()

	for rounds := newRepetition(place); position < len(collection.entries); {
		entry := collection.entries[position]
		if entry.isRemoved {
			position++

			continue
		}

		if !run.goesOn(rounds) {
			return undecided()
		}

		position++

		if last := read(viewedElement(view, entry.key, entry.content)); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// passed counts the entries before a position that were not taken away.
func (object *executedObject) passed(position int) int {
	passed := settings.Zero

	for _, entry := range object.entries[:min(position, len(object.entries))] {
		if !entry.isRemoved {
			passed++
		}
	}

	return passed
}

// eachYield runs a generator and gives each element to the reader. When the
// reader leaves, the generator runs its finally blocks.
func (run *execution) eachYield(generator *executedObject, read func(element executedValue) completion) completion {
	last, _ := run.runGenerator(generator, read)

	return last
}

// runGenerator is eachYield with the value that the generator returns.
func (run *execution) runGenerator(
	generator *executedObject,
	read func(element executedValue) completion,
) (completion, executedValue) {
	const (
		runs  = 1
		stood = 0
	)

	switch {
	case generator.position == runs || !run.countCall():
		return undecided(), unknownExecuted()
	case generator.finished:
		run.depth--

		return normalCompletion(), undefinedValue()
	}

	generator.position, generator.finished = runs, true

	defer func() {
		run.depth--
		generator.position = stood
	}()

	outer, scope, active := run.reader, run.scope, len(run.active)
	reader := &elementReader{read: read, outer: outer, left: normalCompletion(), closes: false}
	run.reader, run.scope = reader, generator.scope
	run.active = append(run.active, generator.scope)

	last := run.executeBody(generator.function)
	run.reader, run.scope, run.active = outer, scope, run.active[:active]

	switch {
	case last.kind == endsUndecided:
		return last, unknownExecuted()
	case last.kind == endsWithThrow && (!reader.closes || reader.left.kind != endsWithThrow):
		return last, unknownExecuted()
	case reader.closes:
		return reader.left, unknownExecuted()
	default:
		return normalCompletion(), last.value
	}
}

// evaluateYield gives an element to the reader of the generator, or passes the
// elements of another iterable on.
func (run *execution) evaluateYield(node *shimast.Node) (executedValue, bool) {
	expression := node.AsYieldExpression()
	given := undefinedValue()

	if expression.Expression != nil {
		evaluated, known := run.evaluate(expression.Expression)
		if !known {
			return evaluated, false
		}

		given = evaluated
	}

	if expression.AsteriskToken == nil {
		return run.give(given)
	}

	return run.passOn(node, given)
}

// passOn gives every element of an iterable to the reader of the generator, and returns
// what another generator returns.
func (run *execution) passOn(node *shimast.Node, given executedValue) (executedValue, bool) {
	pass := func(element executedValue) completion {
		if _, known := run.give(element); !known {
			return run.pending
		}

		return normalCompletion()
	}

	if given.is(generatorForm) {
		last, returned := run.runGenerator(given.object, pass)
		if last.kind != endsNormally {
			run.pending = last

			return unknownExecuted(), false
		}

		return returned, true
	}

	if last := run.each(node, given, pass); last.kind != endsNormally {
		run.pending = last

		return unknownExecuted(), false
	}

	return unknownExecuted(), true
}

// give runs the reader with an element. A reader that leaves lets the generator
// return where it stands.
func (run *execution) give(element executedValue) (executedValue, bool) {
	reader, scope := run.reader, run.scope
	if reader == nil || reader.closes {
		return run.stop()
	}

	run.reader = reader.outer
	last := reader.read(element)
	run.reader, run.scope = reader, scope

	switch last.kind {
	case endsNormally:
		return undefinedValue(), true
	case endsUndecided:
		return run.stop()
	default:
		reader.left, reader.closes = last, true
		run.pending = completion{target: nil, value: undefinedValue(), kind: endsWithReturn}

		return undefinedValue(), false
	}
}

// eachStep reads an iterator that is written by hand: an object whose method
// [Symbol.iterator] returns one with the method next.
func (run *execution) eachStep(
	place *shimast.Node,
	iterable *executedObject,
	read func(element executedValue) completion,
) completion {
	iterator := valueOfObject(iterable)

	if method, found := iterable.fields[iteratorField]; found {
		made, known := run.call(method, nil, callerGoesOn)
		if !known {
			return run.pending
		}

		if !made.is(plainForm) {
			return run.each(place, made, read)
		}

		iterator = made
	}

	next, found := iterator.object.fields[nextMember]
	if !found {
		return undecided()
	}

	return run.eachGiven(place, iterator, next, read)
}

// eachGiven reads what the method next of an iterator gives until it is done.
func (run *execution) eachGiven(
	place *shimast.Node,
	iterator executedValue,
	next executedValue,
	read func(element executedValue) completion,
) completion {
	open := len(run.iterators)
	run.iterators = append(run.iterators, iterator)
	// An error would call the method return of the iterator.
	run.guarded++

	defer func() {
		run.iterators = run.iterators[:open]
		run.guarded--
	}()

	for rounds := newRepetition(place); ; {
		result, known := run.takeNext(rounds, next)
		if !known {
			return run.pending
		}

		if result.isDone.isTrue {
			return normalCompletion()
		}

		if last := read(result.element); last.kind != endsNormally {
			return run.closeIterator(iterator.object, last)
		}
	}
}

// iteratorResult is what the method next of an iterator gives.
type iteratorResult struct {
	element executedValue
	isDone  answer
}

// takeNext calls the method next for a further round.
func (run *execution) takeNext(rounds *repetition, next executedValue) (iteratorResult, bool) {
	unknown := iteratorResult{element: unknownExecuted(), isDone: notKnown()}

	if !run.goesOn(rounds) {
		run.pending = undecided()

		return unknown, false
	}

	given, known := run.call(next, nil, callerGoesOn)
	if !known {
		return unknown, false
	}

	result := resultOfNext(given)
	if !result.isDone.isKnown {
		run.pending = undecided()
	}

	return result, result.isDone.isKnown
}

func resultOfNext(given executedValue) iteratorResult {
	if !given.is(plainForm) {
		return iteratorResult{element: unknownExecuted(), isDone: notKnown()}
	}

	isDone := answered(false)
	if done, found := given.object.fields["done"]; found {
		isDone = done.truth()
	}

	element, found := given.object.fields["value"]
	if !found {
		element = undefinedValue()
	}

	return iteratorResult{element: element, isDone: isDone}
}

// closeIterator calls return of an iterator that is left before its end.
func (run *execution) closeIterator(iterator *executedObject, last completion) completion {
	closing, found := iterator.fields[returnMember]
	if !found || last.kind == endsUndecided {
		return last
	}

	if _, known := run.call(closing, []executedValue{undefinedValue()}, callerGoesOn); !known &&
		(run.pending.kind == endsUndecided || last.kind != endsWithThrow) {
		return run.pending
	}

	return last
}

// bindElements takes the elements of an iterable apart. A pattern without a rest
// element stops when each name has its value, so it counts.
func (run *execution) bindElements(pattern *shimast.Node, content executedValue) completion {
	elements := pattern.AsBindingPattern().Elements.Nodes

	rest := restOf(elements)
	if rest != nil {
		elements = elements[:len(elements)-singleMember]
	}

	if len(elements) == settings.EmptyLength && rest == nil {
		return normalCompletion()
	}

	found, last := run.takeElements(pattern, rest, content, len(elements))
	if last.kind != endsNormally {
		return last
	}

	return run.bindFound(elements, rest, found)
}

// takeElements are the first elements of an iterable, as many as a pattern names, or all
// of them where it has a rest element.
func (run *execution) takeElements(
	pattern, rest *shimast.Node,
	content executedValue,
	count int,
) ([]executedValue, completion) {
	place := pattern
	if rest != nil {
		place = rest
	}

	var found []executedValue

	position := settings.FirstElement
	leaves := completion{target: pattern, value: undefinedValue(), kind: endsWithBreak}

	counted := run.count(&position)
	defer counted()

	last := run.each(place, content, func(element executedValue) completion {
		found = append(found, element)
		position = min(position+singleMember, count)

		if rest == nil && position == count {
			return leaves
		}

		return normalCompletion()
	})
	if last.kind == endsWithBreak && last.target == pattern {
		return found, normalCompletion()
	}

	return found, last
}

// restOf is the rest element at the end of an array pattern, or nil.
func restOf(elements []*shimast.Node) *shimast.Node {
	if len(elements) == settings.EmptyLength {
		return nil
	}

	last := elements[len(elements)-singleMember]
	if last.Kind != shimast.KindBindingElement || last.AsBindingElement().DotDotDotToken == nil {
		return nil
	}

	return last
}

func (run *execution) bindFound(elements []*shimast.Node, rest *shimast.Node, found []executedValue) completion {
	for position, element := range elements {
		if last := run.bindPosition(element, valueAt(found, position)); last.kind != endsNormally {
			return last
		}
	}

	if rest == nil {
		return normalCompletion()
	}

	return run.bind(rest.Name(), listValue(slices.Clone(found[min(len(elements), len(found)):])))
}

// bindPosition binds one element of an array pattern, which can be left out.
func (run *execution) bindPosition(element *shimast.Node, content executedValue) completion {
	if element.Kind != shimast.KindBindingElement || element.Name() == nil {
		return normalCompletion()
	}

	// A default runs between two steps of the iterator, and here after them.
	if !isCalm(element.Initializer()) {
		return undecided()
	}

	return run.bindElement(element, content)
}
