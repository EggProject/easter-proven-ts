package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// firstLength is the length of an array with one element.
const firstLength = 1

// implies is the boolean implication.
func implies(condition, consequence smt.Term) smt.Term {
	return smt.Or(smt.Not(condition), consequence)
}

// shapedArray is an array of a declared shape: every element carries the
// condition of the element shape. A readonly array keeps its snapshot; a
// mutable one gets a new snapshot after a call or a write.
func (prover *prover) shapedArray(declared *shape, label string) *arrayHandle {
	handle := &arrayHandle{
		element: declared.element(), given: nil, label: label, mutable: !declared.readonly,
		isInner: false, undecided: "", epoch: prover.epoch,
		snapshot: nil, fresh: false, identity: newIdentity(), split: nil,
	}
	handle.snapshot = prover.shapedSnapshot(handle, handle.element)

	return handle
}

// shapedSnapshot is a snapshot of a checked array: an unknown length and
// elements that satisfy the element shape.
func (prover *prover) shapedSnapshot(handle *arrayHandle, elementShape *shape) *arraySnapshot {
	length := prover.freshVariable(smt.Float)
	if handle.undecided != "" {
		length = prover.opaqueValue(smt.Float, handle.label+lengthSuffix+handle.undecided).term
	}

	if handle.identity.returned {
		prover.unanalysed(length, handle.label+lengthSuffix+onlyDeclaredReason)
	}

	prover.observe = append(prover.observe, smt.Observed{Label: handle.label + lengthSuffix, Term: length})
	prover.assume([]smt.Term{lengthFact(length)}, handle.label+".length: the length of an array")

	return &arraySnapshot{
		length: length,
		element: func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
			element, facts := prover.freshValue(elementShape, label, node)
			if handle.undecided != "" {
				element = prover.undecided(element, label, handle.undecided)
			}

			if handle.identity.returned {
				prover.onlyDeclared(element, label)
			}

			adopt(element, nil, handle)

			return element, facts
		},
		indexed: map[int]value{}, parts: nil, taken: nil, quantified: nil, instantiating: false,
		read: nil, at: nil, literal: false,
	}
}

// lengthFact is what every array length satisfies: an integer from +0 to
// 2^32 - 1.
func lengthFact(length smt.Term) smt.Term {
	return smt.And(append(leastLengthFacts(length),
		smt.Compare(settings.LessOrEqual, length, smt.Number(longestLength)))...)
}

// unboundedLengthFact is lengthFact without the largest length.
func unboundedLengthFact(length smt.Term) smt.Term { return smt.And(leastLengthFacts(length)...) }

func leastLengthFacts(length smt.Term) []smt.Term {
	return []smt.Term{
		smt.IsInteger(length),
		// A length is ToUint32 of a mathematical value, never -0
		// (TestArrayLengthIsNeverNegativeZero).
		smt.Not(smt.IsNegative(length)),
		smt.Compare(settings.GreaterOrEqual, length, smt.Number(shortestLength)),
	}
}

// unknownArray is an array whose length and elements are not known.
func (prover *prover) unknownArray(label string) *arrayHandle {
	return &arrayHandle{
		element: nil, given: nil, label: label, mutable: false, isInner: false, undecided: "", epoch: prover.epoch,
		snapshot: prover.unknownSnapshot(label), fresh: false, identity: newIdentity(), split: nil,
	}
}

// snapshotOf returns what the prover knows about an array in the current epoch:
// a mutable array read after a call or a write gets a new snapshot. The parts of
// split that a new one describes can be undefined like those before.
func (prover *prover) snapshotOf(handle *arrayHandle) *arraySnapshot {
	known, found := handle.identity.snapshots[prover.epoch]
	if found && prover.past {
		return known
	}

	exposed := handle.isExposed(prover.epoch)
	if !exposed && !prover.readsAgain(handle) {
		return handle.snapshot
	}

	next := known
	if !found {
		next = prover.laterSnapshot(handle, exposed)
	}

	prover.keepGroups(handle, next)

	if prover.past {
		handle.identity.snapshots[prover.epoch] = next

		return next
	}

	handle.identity.snapshots[handle.epoch] = handle.snapshot
	handle.snapshot, handle.epoch = next, prover.epoch

	if exposed {
		// From now on the array is an array the prover knows nothing about.
		handle.element, handle.mutable = nil, true
	}

	return next
}

// laterSnapshot is what is known in the current epoch about an array that was read before it.
func (prover *prover) laterSnapshot(handle *arrayHandle, exposed bool) *arraySnapshot {
	if followed := prover.followedSnapshot(handle); followed != nil {
		return followed
	}

	return prover.nextSnapshot(handle, exposed)
}

// isExposed reports whether a reference without the contract of the array can
// have changed it, and the prover still knows something that this makes false.
func (handle *arrayHandle) isExposed(epoch int) bool {
	return handle.identity.stale(epoch) && (handle.element != nil || !handle.mutable || handle.snapshot.literal)
}

// readsAgain reports whether other code can have changed an array since the
// prover read it: a mutable one, one that a callee borrowed, and a readonly one
// that another reference can write.
func (prover *prover) readsAgain(handle *arrayHandle) bool {
	return handle.epoch != prover.epoch && (handle.mutable || handle.identity.contractAt(prover.epoch) != nil ||
		!prover.keepsReadonly(handle.identity, handle.epoch))
}

// nextSnapshot is a new snapshot of an array that could have changed: exposed
// says that a reference without its contract could have changed it. An array a
// callee borrowed has the type of its parameter.
func (prover *prover) nextSnapshot(handle *arrayHandle, exposed bool) *arraySnapshot {
	contract := handle.identity.contractAt(prover.epoch)

	switch {
	case exposed:
		return prover.changedSnapshot(handle, exposedReason, exposedReason)
	case contract != nil:
		return prover.shapedSnapshot(handle, contract.element())
	case handle.element != nil:
		return prover.shapedSnapshot(handle, handle.element)
	default:
		return prover.changedSnapshot(handle, unknownArrayReason, unknownElementReason)
	}
}

// changedSnapshot is a snapshot of an array that something could have changed:
// whatever changed it, it is still an array.
func (prover *prover) changedSnapshot(handle *arrayHandle, lengthReason, elementReason string) *arraySnapshot {
	unknown := prover.unknownSnapshotBecause(handle.label, lengthReason, elementReason)
	prover.assume([]smt.Term{lengthFact(unknown.length)}, handle.label+".length: the length of an array")

	return unknown
}

// anyElement is an arbitrary element of an array, with the facts it
// satisfies: the facts of the elements, the quantified facts of the array
// and a length of at least one. For an array literal that spreads arrays, the
// length of the array that the element comes from is at least one.
func (prover *prover) anyElement(handle *arrayHandle, node *shimast.Node, label string) (value, []smt.Term) {
	return prover.elementWhen(handle, node, label, smt.BooleanLiteral(true))
}

// elementWhen is anyElement for an element that is one of the array only
// when exists holds (the witness of a quantifier, an element of an array
// derived from this one); the caller makes its facts conditional on exists.
func (prover *prover) elementWhen(
	handle *arrayHandle,
	node *shimast.Node,
	label string,
	exists smt.Term,
) (value, []smt.Term) {
	return prover.elementOf(prover.snapshotOf(handle), node, label, exists)
}

// copiedElement is elementWhen for an array made from another one in an epoch.
func (prover *prover) copiedElement(
	epoch int, source *arrayHandle, node *shimast.Node, label string, exists smt.Term,
) (value, []smt.Term) {
	var (
		element value
		facts   []smt.Term
	)

	prover.copied(epoch, source, func(snapshot *arraySnapshot) {
		element, facts = prover.elementOf(snapshot, node, label, exists)
	})

	return element, facts
}

// copied reads the elements of an array that were copied from it in an epoch. A
// number, a string or a boolean was copied and has the facts of that time. An
// object is shared, and has the facts of now.
func (prover *prover) copied(epoch int, source *arrayHandle, read func(snapshot *arraySnapshot)) {
	if element := givenElement(source); element == nil || holdsNoObject(element) {
		prover.at(epoch, func() { read(prover.snapshotOf(source)) })

		return
	}

	then := prover.snapshotAt(epoch, source)

	prover.inPresent(func() {
		now := prover.snapshotOf(source)
		if now != then {
			// What is known about the elements the source has now does not hold for
			// the ones it had.
			held := *now
			held.length, held.quantified, held.read = then.length, nil, nil
			now = &held
		}

		read(now)
	})
}

// elementOf is an arbitrary element of an array with a snapshot.
func (prover *prover) elementOf(
	snapshot *arraySnapshot, node *shimast.Node, label string, exists smt.Term,
) (value, []smt.Term) {
	elementOf := snapshot.element
	if snapshot.literal {
		elementOf = func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			return prover.literalElement(snapshot, node, label, exists)
		}
	}

	element, facts := elementOf(node, label, exists)
	if !snapshot.literal {
		facts = append(facts, smt.Compare(settings.GreaterOrEqual, snapshot.length, smt.Number(firstLength)))
	}

	snapshot.read = append(snapshot.read, readElement{value: element, inBounds: exists})
	facts = append(facts, quantifiedFacts(snapshot, element, exists)...)

	return element, facts
}

// quantifiedFacts instantiates the quantified facts of an array for one
// element that is in bounds when inBounds holds. The element has to be among the
// read ones already: a callback can add a fact.
func quantifiedFacts(snapshot *arraySnapshot, element value, inBounds smt.Term) []smt.Term {
	if snapshot.instantiating {
		return nil
	}

	return factsAbout(snapshot, element, inBounds)
}

// factsAbout is quantifiedFacts also for what a callback reads. An array has a
// cached element for each literal index, so the callback runs once for each.
func factsAbout(snapshot *arraySnapshot, element value, inBounds smt.Term) []smt.Term {
	outer := snapshot.instantiating
	snapshot.instantiating = true
	facts := make([]smt.Term, settings.EmptyLength, len(snapshot.quantified))

	for _, quantified := range snapshot.quantified {
		if holds, known := quantified.holds(element); known {
			facts = append(facts, implies(smt.And(quantified.guard, inBounds), holds))
		}
	}

	snapshot.instantiating = outer

	return facts
}

// readElements are the elements read of an array until a fact is added.
type readElements struct {
	snapshot *arraySnapshot
	read     []readElement
}

// readBefore are the elements read so far of an array and of every array that it
// spreads, also inside another one.
func (prover *prover) readBefore(handle *arrayHandle) []readElements {
	var (
		before []readElements
		add    func(snapshot *arraySnapshot)
	)

	found := map[*arraySnapshot]bool{}
	add = func(snapshot *arraySnapshot) {
		if found[snapshot] {
			return
		}

		found[snapshot] = true
		before = append(before, readElements{snapshot: snapshot, read: slices.Clone(snapshot.read)})

		for _, part := range snapshot.parts {
			if part.spread != nil {
				prover.copied(part.epoch, part.spread, add)
			}
		}
	}
	add(prover.snapshotOf(handle))

	return before
}

// addQuantified adds a fact that every element of an array satisfies when
// its guard holds, and instantiates it for the elements read before it. An element
// of an array that a literal spreads is an element of the literal, too.
func (prover *prover) addQuantified(fact quantifiedFact, before []readElements, text string) {
	for index := range before {
		prover.addFact(before[index].snapshot, fact, before[index].read, text)
	}
}

func (prover *prover) addFact(snapshot *arraySnapshot, fact quantifiedFact, before []readElement, text string) {
	outer := snapshot.instantiating
	snapshot.instantiating = true
	snapshot.quantified = append(snapshot.quantified, fact)

	for index := range before {
		read := &before[index]
		if holds, known := fact.holds(read.value); known {
			prover.assume([]smt.Term{implies(smt.And(fact.guard, read.inBounds), holds)}, text)
		}
	}

	// Every listed element of an array literal is an element.
	for _, part := range snapshot.parts {
		if holds, known := fact.holds(part.value); known && part.spread == nil {
			prover.assume([]smt.Term{implies(fact.guard, holds)}, text)
		}
	}

	snapshot.instantiating = outer
}

func anyMayBeAbsent(values []value) bool {
	for _, current := range values {
		if current.mayBeAbsent() {
			return true
		}
	}

	return false
}

// indexRead reads values[index] for a literal index. For an array literal
// without spread elements it is the listed value; otherwise the element
// satisfies the facts of the elements when the index is in bounds, and is
// undefined when it is not.
func (prover *prover) indexRead(handle *arrayHandle, index int, node *shimast.Node) value {
	return prover.indexReadIn(prover.snapshotOf(handle), handle.label, index, node)
}

// indexReadIn is indexRead for what is known about an array at one time.
func (prover *prover) indexReadIn(snapshot *arraySnapshot, array string, index int, node *shimast.Node) value {
	if snapshot.literal {
		return prover.literalIndexRead(snapshot, index, node)
	}

	if cached, found := snapshot.indexed[index]; found {
		return cached
	}

	label := array + "[" + strconv.Itoa(index) + "]"
	inBounds := smt.Compare(settings.LessThan, smt.Number(float64(index)), snapshot.length)
	element, facts := snapshot.elementAt(index, node, label, inBounds)
	prover.assume([]smt.Term{implies(inBounds, smt.And(facts...))}, label+": an element when the index is in bounds")

	read := element.withAbsent(smt.Not(inBounds))
	snapshot.read = append(snapshot.read, readElement{value: read, inBounds: inBounds})
	snapshot.indexed[index] = read

	prover.assume(factsAbout(snapshot, element, inBounds), label+": the facts of every element")

	return read
}

// elementAt is the element at a literal index: the one the array knows for the
// position, or an arbitrary one.
func (snapshot *arraySnapshot) elementAt(
	position int,
	node *shimast.Node,
	label string,
	exists smt.Term,
) (value, []smt.Term) {
	if snapshot.at != nil {
		if element, facts, found := snapshot.at(position); found {
			return element, facts
		}
	}

	return snapshot.element(node, label, exists)
}

// symbolicIndexRead reads values[index] for an index that is not a literal:
// when the index is an integer from 0 to below the length, the element
// satisfies the facts of the elements; otherwise it is undefined.
func (prover *prover) symbolicIndexRead(handle *arrayHandle, index value, node *shimast.Node) value {
	prover.readByIndex = true
	snapshot := prover.snapshotOf(handle)
	label := handle.label + "[" + nodeText(prover.file, node.AsElementAccessExpression().ArgumentExpression) + "]"
	inBounds := smt.And(
		smt.Not(absentTerm(index)),
		smt.IsInteger(index.term),
		smt.Compare(settings.GreaterOrEqual, index.term, smt.Number(shortestLength)),
		smt.Compare(settings.LessThan, index.term, snapshot.length),
	)

	elementOf := snapshot.element
	if snapshot.literal {
		elementOf = func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			return prover.literalElement(snapshot, node, label, exists)
		}
	}

	element, facts := elementOf(node, label, inBounds)
	prover.assume([]smt.Term{implies(inBounds, smt.And(facts...))}, label+": an element when the index is in bounds")

	read := element.withAbsent(smt.Not(inBounds))
	snapshot.read = append(snapshot.read, readElement{value: read, inBounds: inBounds})

	prover.assume(quantifiedFacts(snapshot, element, inBounds), label+": the facts of every element")

	return read
}

// literalIndexRead reads a literal index of an array literal. An index behind a
// spread array, or behind the end, is an unanalysed value, which is undefined
// when the array is not that long.
func (prover *prover) literalIndexRead(snapshot *arraySnapshot, index int, node *shimast.Node) value {
	if index < len(snapshot.parts) && !hasSpread(snapshot.parts[:index+singleArgument]) {
		return snapshot.parts[index].value
	}

	text := nodeText(prover.file, node)

	element := prover.withGroup(
		prover.opaqueOf(node, text+" (index not proven in bounds)"), spreadSplit(snapshot.parts), text,
	)

	return element.withAbsent(smt.Compare(settings.LessOrEqual, snapshot.length, smt.Number(float64(index))))
}

// arrayLiteral evaluates [a, b, ...rest]. A hole or a spread of something
// that is not a known array makes the elements unknown.
func (prover *prover) arrayLiteral(node *shimast.Node) value {
	elements := node.AsArrayLiteralExpression().Elements.Nodes
	parts := make([]arrayPart, settings.EmptyLength, len(elements))
	known := true

	for _, element := range elements {
		part, partKnown := prover.arrayLiteralPart(element)
		known = known && partKnown

		parts = append(parts, part)
	}

	if !known {
		return prover.unknownList(node)
	}

	return prover.listOfParts(node, parts)
}

// unknownList is the list of a literal or of children with a part that is not followed.
func (prover *prover) unknownList(node *shimast.Node) value {
	unknown := arrayOf(prover.unknownArray(nodeText(prover.file, node)))
	if prover.analyzer.holdsReferences(node) {
		unknown.source = node
	}

	return unknown
}

// listOfParts is the list that an array literal or the children of an element make.
func (prover *prover) listOfParts(node *shimast.Node, parts []arrayPart) value {
	made := madeIdentity()
	made.isLocal = prover.isLocallyMade(node)

	return arrayOf(&arrayHandle{
		element: nil, given: nil, label: nodeText(prover.file, node), mutable: false, isInner: false, undecided: "",
		epoch: prover.epoch, fresh: true,
		identity: made, split: spreadSplit(parts),
		snapshot: &arraySnapshot{
			literal: true, parts: parts, taken: nil, length: literalLength(parts), element: nil,
			indexed:    map[int]value{},
			quantified: nil, instantiating: false, read: nil, at: nil,
		},
	})
}

// literalLength is the length of an array literal. The elements written one by one are
// one number: a sum of ones has a term for every element, and each of them holds all
// the ones before it.
func literalLength(parts []arrayPart) smt.Term {
	listed, lengths := settings.EmptyLength, []smt.Term(nil)

	for _, part := range parts {
		if part.spread == nil {
			listed++
		} else {
			lengths = append(lengths, part.copied.length)
		}
	}

	if listed > settings.EmptyLength || len(lengths) == settings.EmptyLength {
		lengths = append([]smt.Term{smt.Number(float64(listed))}, lengths...)
	}

	length := lengths[settings.FirstElement]
	for _, more := range lengths[singleArgument:] {
		length = smt.Arithmetic(addition, length, more)
	}

	return length
}

// arrayLiteralPart evaluates one element of an array literal and returns its
// part, and false when it is not known.
func (prover *prover) arrayLiteralPart(element *shimast.Node) (arrayPart, bool) {
	switch element.Kind {
	case shimast.KindOmittedExpression:
		return arrayPart{
			spread: nil, copied: nil, value: absentValue(), epoch: prover.epoch,
		}, false
	case shimast.KindSpreadElement:
		spread := prover.value(element.Expression())
		prover.implicitRun(element)

		if spread.array == nil || spread.mayBeAbsent() {
			return arrayPart{
				spread: nil, copied: nil, value: unknownValue(), epoch: prover.epoch,
			}, false
		}

		copied := prover.snapshotOf(spread.array)
		part := arrayPart{spread: spread.array, copied: copied, value: unknownValue(), epoch: prover.epoch}

		return part, true
	default:
		part := arrayPart{
			spread: nil, copied: nil, value: prover.stored(prover.value(element)), epoch: prover.epoch,
		}

		return part, true
	}
}

// spreadSplit is a result of split with groups whose parts an array literal
// copies, or nil.
func spreadSplit(parts []arrayPart) *splitResult {
	for _, part := range parts {
		if part.spread != nil && groupsOf(part.spread) != nil {
			return part.spread.split
		}
	}

	return nil
}

func hasSpread(parts []arrayPart) bool {
	for _, part := range parts {
		if part.spread != nil {
			return true
		}
	}

	return false
}
