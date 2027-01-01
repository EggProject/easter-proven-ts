package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A loop carries an array that it changes with its length, and with the element at one index,
// which is any number that the loop does not change. What an invariant says about the element at
// that index holds for the element at every index, because nothing else is known about it.

// carriedList is an array that a loop changes.
type carriedList struct {
	handle *arrayHandle
	// start is the array at the start of an arbitrary iteration.
	start *arraySnapshot
	// index is the index of the element, whose slot is element, or notFound when the loop does not
	// carry it. absent is the slot of whether it is undefined, length the one of the length.
	index   elementIndex
	element int
	absent  int
	length  int
}

// namedList is an array and an expression that names it.
type namedList struct {
	handle *arrayHandle
	name   *shimast.Node
}

// startedList is an array before a loop that changes it, and an arbitrary element of it.
type startedList struct {
	handle  *arrayHandle
	sort    *smt.Sort
	element value
	length  smt.Term
	index   elementIndex
}

// anyIndex is an index that nothing is known about. All loops of a function have the same one, so
// that a loop inside of another one can use what that one says about the element.
func (prover *prover) anyIndex() elementIndex {
	if prover.arbitraryIndex == nil {
		prover.arbitraryIndex = &elementIndex{
			term: prover.freshVariable(smt.Float), text: "...", position: notUnrolling, isLiteral: false,
		}
	}

	return *prover.arbitraryIndex
}

// startList reads an array before a loop that changes it.
func (prover *prover) startList(named namedList) startedList {
	handle, index := named.handle, prover.anyIndex()
	before := prover.snapshotOf(handle)

	started := startedList{
		handle: handle, index: index, length: before.length, sort: prover.sortOfElements(named.name),
		element: prover.readAt(before, handle.label, &index, nil).value,
	}

	if isEmpty := before.length.Text == smt.Number(shortestLength).Text; isEmpty && started.sort != nil {
		// Whatever is said about an element holds for an array without one.
		started.element = scalarValue(prover.freshVariable(*started.sort))
	}

	return started
}

// sortOfElements is the sort of every element that the type of an array allows, or nil.
func (prover *prover) sortOfElements(array *shimast.Node) *smt.Sort {
	declared := prover.changedType(array)
	if declared == nil || declared.kind != shapeArray || declared.element().kind != shapeScalar {
		return nil
	}

	sort := sortOfPrimitive(declared.element().contract.Primitive)

	return &sort
}

// carryList makes an array that a loop changes a part of its state.
func (prover *prover) carryList(current *loop, parts *carriedParts, started *startedList) {
	handle, index, initial := started.handle, started.index, started.element
	carried := carriedList{
		handle: handle, index: index, element: notFound, absent: notFound, length: len(current.slots),
		start: prover.listState(parts, started),
	}
	parts.lists[handle.identity] = carried.start

	label := handle.label + lengthSuffix
	current.slots = append(current.slots, loopSlot{
		state:     carried.start.length,
		initial:   started.length,
		next:      carried.start.length,
		label:     label,
		isElement: false,
	})

	element := prover.readAt(carried.start, handle.label, &index, nil).value
	if element.isScalar() && initial.isScalar() && initial.term.Sort == element.term.Sort {
		label = "an element of " + handle.label
		carried.element, carried.absent = len(current.slots), len(current.slots)+firstLength
		current.slots = append(current.slots, loopSlot{
			state: element.term, initial: initial.term, next: element.term, label: label, isElement: true,
		}, loopSlot{
			state: absentTerm(element), initial: absentTerm(initial), next: absentTerm(element),
			label: label + absentSuffix, isElement: true,
		})
	}

	current.lists = append(current.lists, carried)
}

// listState is an array at the start of an arbitrary iteration. An element has the type that the
// array has, and can be undefined: a write behind the end leaves such elements.
func (prover *prover) listState(parts *carriedParts, started *startedList) *arraySnapshot {
	handle := started.handle
	length := prover.freshVariable(smt.Float)
	prover.assume([]smt.Term{lengthFact(length)}, handle.label+".length: the length of an array")

	state := prover.snapshotWith(
		handle,
		&listContents{length: length, at: nil, parts: nil, taken: nil, listed: false, order: nil},
	)
	isTyped := handle.element != nil && !handle.isExposed(prover.epoch)
	state.element = func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
		switch {
		case isTyped:
			return prover.typedElement(started, node, label)
		case started.sort != nil:
			element := scalarValue(prover.freshVariable(*started.sort))

			return element.withAbsent(prover.freshVariable(smt.Boolean)), nil
		default:
			return prover.opaqueOf(node, label+unknownElementReason), nil
		}
	}

	return parts.noted(state)
}

// typedElement is an arbitrary element of an array whose elements have a type, at the start of an
// arbitrary iteration. Its type is a fact only when every element had it before the loop.
func (prover *prover) typedElement(started *startedList, node *shimast.Node, label string) (value, []smt.Term) {
	element, facts := prover.freshValue(started.handle.element, label, node)
	adopt(element, nil, started.handle)

	if !element.isScalar() {
		return element, facts
	}

	fact := smt.And(facts...)

	if !element.mayBeAbsent() {
		element = element.withAbsent(prover.freshVariable(smt.Boolean))
		fact = smt.Or(*element.absent, fact)
	}

	return element, []smt.Term{started.heldBefore(fact, element)}
}

// heldBefore is a fact about an element at the start of an arbitrary iteration under the
// condition that it held for every element before the loop.
func (started *startedList) heldBefore(fact smt.Term, element value) smt.Term {
	before := started.element
	if !before.isScalar() || before.term.Sort != element.term.Sort {
		return fact
	}

	held := implies(started.index.isIn(started.length), smt.Substitute(fact, map[string]smt.Term{
		element.term.Text: before.term, element.absent.Text: absentTerm(before),
	}))

	return implies(held, fact)
}

// carriedLists are the arrays of a loop at the current place.
func (prover *prover) carriedLists(current *loop) []*arraySnapshot {
	lists := make([]*arraySnapshot, len(current.lists))
	for index := range current.lists {
		lists[index] = prover.snapshotOf(current.lists[index].handle)
	}

	return lists
}

// endLists records the arrays of a loop at the end of its body.
func (prover *prover) endLists(current *loop) {
	for index := range current.lists {
		changed := &current.lists[index]
		end := prover.snapshotOf(changed.handle)
		current.slots[changed.length].next = end.length

		if changed.element == notFound {
			continue
		}

		element := prover.readAt(end, changed.handle.label, &changed.index, nil).value
		slot := &current.slots[changed.element]
		current.slots[changed.absent].next = absentTerm(element)

		switch {
		case isAlwaysAbsent(&element):
			slot.next = slot.state
		case element.isScalar() && element.term.Sort == slot.state.Sort:
			slot.next = element.term
		default:
			slot.next = prover.opaqueValue(
				slot.state.Sort, slot.label+" (assigned a value the prover does not analyse in a loop)",
			).term
		}
	}
}

// listCandidates are the candidates about every element of an array that a loop changes.
func (prover *prover) listCandidates(current *loop, changed *carriedList) []candidate {
	if changed.element == notFound {
		return nil
	}

	slot, absent := &current.slots[changed.element], current.elementOf(changed).absent
	isElement := changed.index.isIn(current.slots[changed.length].state)
	isDefined := smt.Not(absent)
	candidates := []candidate{{
		term: implies(isElement, isDefined), text: "every element of " + changed.handle.label + " is defined",
		element: &isDefined,
	}}

	for _, contract := range prover.analyzer.libraryContracts() {
		if sortOfPrimitive(contract.Primitive) != slot.state.Sort {
			continue
		}

		for _, about := range contractCandidates(contract, slot.state, strings.TrimPrefix(slot.label, "an ")) {
			holds := smt.Or(absent, about.term)
			candidates = append(candidates, candidate{
				term: implies(isElement, holds), text: "every " + about.text, element: &holds,
			})
		}
	}

	return candidates
}

// holdsForEvery says what the invariants of a loop say about one element of an array for each of
// its elements at the start of an iteration.
func (prover *prover) holdsForEvery(current *loop) {
	isReached := smt.And(current.entryPath...)

	for index := range current.lists {
		changed := &current.lists[index]
		for _, kept := range current.keptOf(changed) {
			said := prover.overState(*kept.element, current)
			fact := quantifiedFact{guard: isReached, holds: current.elementOf(changed).saying(said)}
			prover.addFact(changed.start, fact, changed.start.read,
				"loop invariant of the "+current.kind+" at "+current.location+": "+kept.text)
		}
	}
}

// keptOf are the invariants of a loop about the elements of an array.
func (current *loop) keptOf(changed *carriedList) []candidate {
	if changed.element == notFound {
		return nil
	}

	names := map[string]bool{current.elementOf(changed).absent.Text: true}

	return slices.DeleteFunc(slices.Clone(current.kept), func(kept candidate) bool {
		return kept.element == nil || !mentionsAny(*kept.element, names)
	})
}

// carriedElement is the element at one index that a loop carries.
type carriedElement struct{ state, absent smt.Term }

func (current *loop) elementOf(changed *carriedList) *carriedElement {
	return &carriedElement{
		state: current.slots[changed.element].state, absent: current.slots[changed.absent].state,
	}
}

// saying is what a term about the element says about any other one.
func (element *carriedElement) saying(about smt.Term) func(other value) (smt.Term, bool) {
	return func(other value) (smt.Term, bool) {
		if !other.isScalar() || other.term.Sort != element.state.Sort {
			return smt.BooleanLiteral(false), false
		}

		return smt.Substitute(about, map[string]smt.Term{
			element.state.Text: other.term, element.absent.Text: absentTerm(other),
		}), true
	}
}

// listsChanged are the arrays that the code of a loop changes, and that the same variable names in
// every iteration.
func (prover *prover) listsChanged(specification *loopSpecification) []namedList {
	var changed []namedList

	visitAll(specification.node, func(node *shimast.Node) {
		if !isListChange(node) {
			return
		}

		held := namedList{
			handle: prover.steadyValue(node.Expression(), specification).array, name: node.Expression(),
		}
		if held.handle != nil && !slices.ContainsFunc(changed, held.isSameAs) {
			changed = append(changed, held)
		}
	})

	return changed
}

// isSameAs reports whether two expressions name one array.
func (named namedList) isSameAs(other namedList) bool {
	return named.handle.identity == other.handle.identity
}

// isListChange reports whether a node writes an element of an array, or calls a method that
// changes one.
func isListChange(node *shimast.Node) bool {
	if !isMemberAccess(node) {
		return false
	}

	_, isChange := listChanges()[nameOfMethod(node)]

	return isWrittenPlace(node) || isChange && isCalled(node)
}

// nameOfMethod is the name that a property access reads, or "".
func nameOfMethod(access *shimast.Node) string {
	if access.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	return access.Name().Text()
}
