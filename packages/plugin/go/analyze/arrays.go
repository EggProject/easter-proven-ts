package analyze

import (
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
		element: declared.element(), given: nil, label: label, mutable: !declared.readonly, epoch: prover.epoch,
		snapshot: nil, fresh: false, identity: newIdentity(),
	}
	handle.snapshot = prover.shapedSnapshot(handle, handle.element)

	return handle
}

// shapedSnapshot is a snapshot of a checked array: an unknown length and
// elements that satisfy the element shape.
func (prover *prover) shapedSnapshot(handle *arrayHandle, elementShape *shape) *arraySnapshot {
	length := prover.freshVariable(smt.Float)
	prover.observe = append(prover.observe, smt.Observed{Label: handle.label + ".length", Term: length})
	prover.assume([]smt.Term{lengthFact(length)}, handle.label+".length: the length of an array")

	return &arraySnapshot{
		length: length,
		element: func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
			element, facts := prover.freshValue(elementShape, label, node)
			adopt(element, nil, handle)

			return element, facts
		},
		indexed: map[int]value{}, parts: nil, quantified: nil, read: nil, literal: false,
	}
}

// lengthFact is what every array length satisfies: an integer from +0 to
// 2^32 - 1.
func lengthFact(length smt.Term) smt.Term {
	return smt.And(
		smt.IsInteger(length),
		// A length is ToUint32 of a mathematical value, never -0
		// (TestArrayLengthIsNeverNegativeZero).
		smt.Not(smt.IsNegative(length)),
		smt.Compare(settings.GreaterOrEqual, length, smt.Number(shortestLength)),
		smt.Compare(settings.LessOrEqual, length, smt.Number(longestLength)),
	)
}

// unknownArray is an array whose length and elements are not known.
func (prover *prover) unknownArray(label string) *arrayHandle {
	return &arrayHandle{
		element: nil, given: nil, label: label, mutable: false, epoch: prover.epoch,
		snapshot: prover.unknownSnapshot(label), fresh: false, identity: newIdentity(),
	}
}

// snapshotOf returns what the prover knows about an array now: a mutable
// array read after a call or a write gets a new snapshot.
func (prover *prover) snapshotOf(handle *arrayHandle) *arraySnapshot {
	if handle.identity.stale(prover.epoch) && (handle.element != nil || !handle.mutable || handle.snapshot.literal) {
		// From now on the array is an array the prover knows nothing about.
		handle.element, handle.mutable, handle.epoch = nil, true, prover.epoch
		handle.snapshot = prover.unknownSnapshotBecause(handle.label, exposedReason, exposedReason)

		return handle.snapshot
	}

	if snapshot, found := prover.contractSnapshot(handle); found {
		return snapshot
	}

	if prover.snapshotHolds(handle) {
		return handle.snapshot
	}

	handle.epoch = prover.epoch
	if handle.element != nil {
		handle.snapshot = prover.shapedSnapshot(handle, handle.element)
	} else {
		handle.snapshot = prover.unknownSnapshot(handle.label)
	}

	return handle.snapshot
}

// snapshotHolds reports whether nothing can have changed an array since its
// snapshot was made.
func (prover *prover) snapshotHolds(handle *arrayHandle) bool {
	return handle.epoch == prover.epoch || !handle.mutable && prover.keepsReadonly(handle.identity, handle.epoch)
}

// contractSnapshot is a new snapshot of an array whose facts the type of the
// parameter a callee borrowed it as gives in this epoch, and false for any
// other array.
func (prover *prover) contractSnapshot(handle *arrayHandle) (*arraySnapshot, bool) {
	contract := handle.identity.contractAt(prover.epoch)
	if contract == nil || handle.epoch == prover.epoch {
		return nil, false
	}

	handle.epoch = prover.epoch
	handle.snapshot = prover.shapedSnapshot(handle, contract.element())

	return handle.snapshot, true
}

// anyElement is an arbitrary element of an array, with the facts it
// satisfies: the facts of the elements, the quantified facts of the array
// and a length of at least one.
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

// copiedElement is elementWhen for an array made from another one: copied is
// what was known about source then. A number, a string or a boolean was copied
// and has the facts of that time. An object is shared, and has the facts of
// now.
func (prover *prover) copiedElement(
	source *arrayHandle, copied *arraySnapshot, node *shimast.Node, label string, exists smt.Term,
) (value, []smt.Term) {
	if source.element != nil && holdsNoObject(source.element) {
		return prover.elementOf(copied, node, label, exists)
	}

	return prover.elementWhen(source, node, label, exists)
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
	facts = append(facts, smt.Compare(settings.GreaterOrEqual, snapshot.length, smt.Number(firstLength)))
	facts = append(facts, quantifiedFacts(snapshot, element, exists)...)
	snapshot.read = append(snapshot.read, readElement{value: element, inBounds: exists})

	return element, facts
}

// quantifiedFacts instantiates the quantified facts of an array for one
// element that is in bounds when inBounds holds.
func quantifiedFacts(snapshot *arraySnapshot, element value, inBounds smt.Term) []smt.Term {
	facts := make([]smt.Term, settings.EmptyLength, len(snapshot.quantified))

	for _, quantified := range snapshot.quantified {
		if holds, known := quantified.holds(element); known {
			facts = append(facts, implies(smt.And(quantified.guard, inBounds), holds))
		}
	}

	return facts
}

// addQuantified adds a fact that every element of an array satisfies when
// its guard holds, and instantiates it for the elements read so far.
func (prover *prover) addQuantified(handle *arrayHandle, fact quantifiedFact, text string) {
	snapshot := prover.snapshotOf(handle)
	snapshot.quantified = append(snapshot.quantified, fact)

	for index := range snapshot.read {
		read := &snapshot.read[index]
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
}

// literalElement is an arbitrary element of an array literal: one of its
// listed values or an element of one of its spread arrays.
func (prover *prover) literalElement(
	snapshot *arraySnapshot,
	node *shimast.Node,
	label string,
	exists smt.Term,
) (value, []smt.Term) {
	candidates := make([]value, settings.EmptyLength, len(snapshot.parts))

	var facts []smt.Term

	for _, part := range snapshot.parts {
		if part.spread == nil {
			candidates = append(candidates, part.value)

			continue
		}

		element, elementFacts := prover.copiedElement(part.spread, part.copied, node, label, exists)
		candidates = append(candidates, element)
		facts = append(facts, elementFacts...)
	}

	element, chosen := prover.oneOf(candidates, node, label)

	return element, append(facts, chosen...)
}

// oneOf is a value that is one of candidates: for numbers, strings and
// booleans a new constant equal to one of them, for objects the candidates
// chosen by new conditions.
func (prover *prover) oneOf(candidates []value, node *shimast.Node, label string) (value, []smt.Term) {
	if len(candidates) == settings.EmptyLength {
		return prover.opaqueOf(node, label+" (an element of an empty array)"), nil
	}

	if terms, scalar := scalarTerms(candidates, candidates[settings.FirstElement].term.Sort); scalar &&
		!anyMayBeAbsent(candidates) {
		element := prover.freshVariable(terms[settings.FirstElement].Sort)

		options := make([]smt.Term, settings.EmptyLength, len(terms))
		for _, term := range terms {
			options = append(options, smt.Equal(element, term))
		}

		return scalarValue(element), []smt.Term{smt.Or(options...)}
	}

	chosen := candidates[settings.FirstElement]
	for _, candidate := range candidates[singleArgument:] {
		chosen = mergeValue(prover.freshVariable(smt.Boolean), candidate, chosen)
	}

	return chosen, nil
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
	snapshot := prover.snapshotOf(handle)
	if snapshot.literal {
		return prover.literalIndexRead(snapshot, index, node)
	}

	if cached, found := snapshot.indexed[index]; found {
		return cached
	}

	label := handle.label + "[" + strconv.Itoa(index) + "]"
	inBounds := smt.Compare(settings.LessThan, smt.Number(float64(index)), snapshot.length)
	element, facts := snapshot.element(node, label, inBounds)
	prover.assume([]smt.Term{implies(inBounds, smt.And(facts...))}, label+": an element when the index is in bounds")
	prover.assume(quantifiedFacts(snapshot, element, inBounds), label+": the facts of every element")

	element = element.withAbsent(smt.Not(inBounds))
	snapshot.read = append(snapshot.read, readElement{value: element, inBounds: inBounds})
	snapshot.indexed[index] = element

	return element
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
	prover.assume(quantifiedFacts(snapshot, element, inBounds), label+": the facts of every element")

	element = element.withAbsent(smt.Not(inBounds))
	snapshot.read = append(snapshot.read, readElement{value: element, inBounds: inBounds})

	return element
}

// literalIndexRead reads a literal index of an array literal.
func (prover *prover) literalIndexRead(snapshot *arraySnapshot, index int, node *shimast.Node) value {
	if index >= len(snapshot.parts) {
		return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
	}

	for _, part := range snapshot.parts[:index+singleArgument] {
		if part.spread != nil {
			return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
		}
	}

	return snapshot.parts[index].value
}

// arrayLiteral evaluates [a, b, ...rest]. A hole or a spread of something
// that is not a known array makes the elements unknown.
func (prover *prover) arrayLiteral(node *shimast.Node) value {
	elements := node.AsArrayLiteralExpression().Elements.Nodes
	parts := make([]arrayPart, settings.EmptyLength, len(elements))
	length := smt.Number(float64(settings.EmptyLength))
	known := true

	for _, element := range elements {
		part, partLength, partKnown := prover.arrayLiteralPart(element)
		known = known && partKnown

		parts = append(parts, part)
		length = smt.Arithmetic(addition, length, partLength)
	}

	label := nodeText(prover.file, node)
	if !known {
		return arrayOf(prover.unknownArray(label))
	}

	if len(parts) == len(elements) && !hasSpread(parts) {
		length = smt.Number(float64(len(parts)))
	}

	return arrayOf(&arrayHandle{
		element: nil, given: nil, label: label, mutable: false, epoch: prover.epoch, fresh: true,
		identity: newIdentity(),
		snapshot: &arraySnapshot{
			literal: true, parts: parts, length: length, element: nil, indexed: map[int]value{},
			quantified: nil, read: nil,
		},
	})
}

// arrayLiteralPart evaluates one element of an array literal and returns its
// part, the number of elements it adds, and false when it is not known.
func (prover *prover) arrayLiteralPart(element *shimast.Node) (arrayPart, smt.Term, bool) {
	switch element.Kind {
	case shimast.KindOmittedExpression:
		return arrayPart{spread: nil, copied: nil, value: absentValue()}, smt.Number(firstLength), false
	case shimast.KindSpreadElement:
		spread := prover.value(element.Expression())
		if spread.array == nil || spread.mayBeAbsent() {
			return arrayPart{spread: nil, copied: nil, value: unknownValue()}, smt.Number(firstLength), false
		}

		copied := prover.snapshotOf(spread.array)

		return arrayPart{spread: spread.array, copied: copied, value: unknownValue()}, copied.length, true
	default:
		return arrayPart{
			spread: nil, copied: nil, value: prover.stored(prover.value(element)),
		}, smt.Number(firstLength), true
	}
}

func hasSpread(parts []arrayPart) bool {
	for _, part := range parts {
		if part.spread != nil {
			return true
		}
	}

	return false
}
