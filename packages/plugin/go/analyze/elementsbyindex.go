package analyze

import (
	"maps"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// An array has one element at one place, whoever reads it: a loop in its second iteration,
// prices[1], prices[prices.length - 1] or the element that shows that prices.includes(3). So
// two elements read of one array are equal when their indexes are (the functional consistency
// of Ackermann, instead of a quantified axiom about arrays).

// elementIndex is an index in an array: a number that is known, or a term.
type elementIndex struct {
	text      string
	term      smt.Term
	position  int
	isLiteral bool
}

func indexAt(position int) elementIndex {
	return elementIndex{
		term: smt.Number(float64(position)), text: strconv.Itoa(position), position: position, isLiteral: true,
	}
}

// indexOfTerm is the index that a term gives.
func indexOfTerm(term smt.Term, text string) elementIndex {
	if position, found := literalIndex(scalarValue(term)); found {
		return indexAt(position)
	}

	return elementIndex{term: term, text: text, position: notUnrolling, isLiteral: false}
}

// movedBy is the index a number of places behind this one.
func (index *elementIndex) movedBy(places int) elementIndex {
	if index.isLiteral {
		return indexAt(index.position + places)
	}

	return elementIndex{
		term: calculated(addition, index.term, smt.Number(float64(places))), text: index.text,
		position: notUnrolling, isLiteral: false,
	}
}

// isIn is the condition under which an array of a length has the index.
func (index *elementIndex) isIn(length smt.Term) smt.Term {
	if index.isLiteral {
		return smt.Compare(settings.LessThan, index.term, length)
	}

	return smt.And(
		smt.IsInteger(index.term),
		smt.Compare(settings.GreaterOrEqual, index.term, smt.Number(shortestLength)),
		smt.Compare(settings.LessThan, index.term, length),
	)
}

// indexRead reads values[index] for a literal index: the element at that place, which is
// undefined when the index is not in bounds.
func (prover *prover) indexRead(handle *arrayHandle, position int, node *shimast.Node) value {
	return prover.indexReadIn(prover.snapshotOf(handle), handle.label, indexAt(position), node)
}

// indexReadIn is indexRead for what is known about an array at one time.
func (prover *prover) indexReadIn(
	snapshot *arraySnapshot, array string, index elementIndex, node *shimast.Node,
) value {
	if position := index.position; snapshot.literal && index.isLiteral && position < len(snapshot.parts) &&
		!hasSpread(snapshot.parts[:position+singleArgument]) {
		return snapshot.parts[position].value
	}

	read := prover.readAt(snapshot, array, &index, node)

	return read.value.withAbsent(smt.Not(read.inBounds))
}

// symbolicIndexRead reads values[index] for an index that is not a literal.
func (prover *prover) symbolicIndexRead(handle *arrayHandle, index value, node *shimast.Node) value {
	place := indexOfTerm(index.term, nodeText(prover.file, node.AsElementAccessExpression().ArgumentExpression))
	read := prover.readAt(prover.snapshotOf(handle), handle.label, &place, node)
	element := read.value.withAbsent(smt.Not(read.inBounds))

	if index.mayBeAbsent() {
		return element.withAbsent(absentTerm(index))
	}

	return element
}

// copiedElementAt is the element at an index of an array made from another one in an epoch.
func (prover *prover) copiedElementAt(epoch int, source *arrayHandle, index elementIndex) value {
	var element value

	prover.copied(epoch, source, func(snapshot *arraySnapshot) {
		element = prover.readAt(snapshot, source.label, &index, nil).value
	})

	return element
}

// readAt is the element at an index, which is one of the array when the index is in bounds.
func (prover *prover) readAt(
	snapshot *arraySnapshot, array string, index *elementIndex, node *shimast.Node,
) *readElement {
	if known, found := snapshot.indexed[index.term.Text]; found {
		return known
	}

	label := array + "[" + index.text + "]"
	inBounds := index.isIn(snapshot.length)
	element, facts, isDerived := prover.newElementAt(snapshot, index, node, label, inBounds)
	prover.assume([]smt.Term{implies(inBounds, smt.And(facts...))}, label+": an element when the index is in bounds")

	read := &readElement{index: index, value: element, inBounds: inBounds, isDerived: isDerived}

	if snapshot.literal {
		snapshot.read = append(snapshot.read, *read)
	} else {
		if snapshot.order != nil {
			prover.inOrder(snapshot, label, read)
		}

		prover.compareElements(snapshot, label, read)
	}

	snapshot.indexed[index.term.Text] = read

	if index.isLiteral {
		prover.assume(factsAbout(snapshot, element, inBounds), label+": the facts of every element")
	} else {
		prover.assume(quantifiedFacts(snapshot, element, inBounds), label+": the facts of every element")
	}

	return read
}

// newElementAt is the element at an index that was not read before: the one the array knows for
// the place, or an arbitrary one. It reports whether what the array was before the change gives it.
func (prover *prover) newElementAt(
	snapshot *arraySnapshot, index *elementIndex, node *shimast.Node, label string, inBounds smt.Term,
) (value, []smt.Term, bool) {
	if snapshot.literal {
		element, facts := prover.literalElementAt(snapshot, index, node, label, inBounds)

		return element, facts, false
	}

	if snapshot.at != nil {
		if element, facts, found := snapshot.at(*index); found {
			return element, facts, true
		}
	}

	element, facts := snapshot.element(node, label, inBounds)

	return element, facts, false
}

// placedPart is an element that an array literal has at an index when isHere holds and no
// placedPart before it is there.
type placedPart struct {
	value  value
	isHere smt.Term
}

// literalElementAt is the element at an index of an array literal: each element that it lists
// has one place, and an array that it spreads has as many as it is long.
func (prover *prover) literalElementAt(
	snapshot *arraySnapshot, index *elementIndex, node *shimast.Node, label string, inBounds smt.Term,
) (value, []smt.Term) {
	element := unknownValue()
	if len(snapshot.parts) <= settings.MaximumToldApart {
		element = chosenPart(prover.partsAt(snapshot, index))
	}

	if element.isKnown() {
		return element, nil
	}

	arbitrary, facts := prover.literalElement(snapshot, node, label, inBounds)

	return prover.undecided(arbitrary, label, " (its place in the array is not modelled)"), facts
}

// partsAt are the elements of an array literal that can be at an index.
func (prover *prover) partsAt(snapshot *arraySnapshot, index *elementIndex) []placedPart {
	var placed []placedPart

	// rest is the index behind the last spread array, and listed the number of elements since.
	rest, listed := index.term, settings.EmptyLength

	for position := range snapshot.parts {
		part := &snapshot.parts[position]
		place := calculated(settings.Subtraction, rest, smt.Number(float64(listed)))
		listed++

		isHere := compared("===", place, smt.Number(settings.FirstElement))

		if part.spread != nil {
			isHere = compared(settings.LessThan, place, part.copied.length)
			rest, listed = calculated(settings.Subtraction, place, part.copied.length), settings.EmptyLength
		}

		if isHere.Text == settings.FalseText {
			continue
		}

		placed = append(placed, placedPart{value: prover.partAt(part, place, index.text), isHere: isHere})

		if isHere.Text == settings.TrueText {
			break
		}
	}

	return placed
}

// partAt is the element that a part of an array literal has at a place in it.
func (prover *prover) partAt(part *arrayPart, place smt.Term, text string) value {
	if part.spread == nil {
		return part.value
	}

	return prover.copiedElementAt(part.epoch, part.spread, indexOfTerm(place, text))
}

// chosenPart is the first of the parts that is at the index, for an index that is in bounds.
func chosenPart(placed []placedPart) value {
	if len(placed) == settings.EmptyLength {
		return unknownValue()
	}

	last := len(placed) - singleArgument
	chosen := placed[last].value

	for index := last - singleArgument; index >= settings.FirstElement; index-- {
		chosen = mergeValue(placed[index].isHere, placed[index].value, chosen)
	}

	return chosen
}

// compareElements adds an element read of an array to those read before, and the fact that it
// is each of them when both are at one place. Two elements that come from what the array was before
// a change need no such fact: the elements they come from have it.
func (prover *prover) compareElements(snapshot *arraySnapshot, label string, read *readElement) {
	if (read.index == nil || !read.index.isLiteral) && !read.isDerived {
		snapshot.unplaced++
	}

	if snapshot.unplaced > settings.MaximumComparedElements {
		read.value = prover.undecided(read.value, label, " (one of too many elements read of the array)")
	} else {
		always := smt.BooleanLiteral(true)
		prover.compareWith(arrayPeer{snapshot: snapshot, isOne: always}, snapshot, label, read)

		for _, peer := range snapshot.peers {
			prover.compareWith(peer, snapshot, label, read)
		}
	}

	snapshot.read = append(snapshot.read, *read)
}

// compareWith compares an element with those read of an array that is the same one when a
// condition holds.
func (prover *prover) compareWith(peer arrayPeer, snapshot *arraySnapshot, label string, read *readElement) {
	for index := range peer.snapshot.read {
		earlier := &peer.snapshot.read[index]
		if peer.snapshot == snapshot && read.isDerived && earlier.isDerived ||
			!canDiffer(&read.value, &earlier.value) ||
			read.index != nil && earlier.index != nil && read.index.isApart(earlier.index) {
			continue
		}

		prover.place(snapshot, label, read)
		prover.place(peer.snapshot, label, earlier)
		prover.relate(
			smt.And(
				peer.isOne, read.inBounds, earlier.inBounds,
				compared("===", read.index.term, earlier.index.term),
			),
			read.value, earlier.value, label+": the same element at the same index",
		)
	}
}

// isApart reports whether two indexes are never the same one.
func (index *elementIndex) isApart(other *elementIndex) bool {
	return index.isLiteral && other.isLiteral && index.position != other.position
}

// canDiffer reports whether two values of one place are described apart from one another.
func canDiffer(one, other *value) bool {
	switch {
	case one.isScalar():
		return one.term.Sort == other.term.Sort && one.term.Text != other.term.Text && other.isScalar()
	case one.object != nil:
		return one.object != other.object && one.object.isShaped() && other.object.isShaped()
	default:
		return one.array != nil && other.array != nil && one.array.snapshot != other.array.snapshot
	}
}

// isShaped reports whether the fields of an object are known by its type.
func (object *objectValue) isShaped() bool {
	return object != nil && object.shape != nil && object.merged == nil && !object.isLiteral
}

// objectPeer is another description of an object, which is the same one when isOne holds.
type objectPeer struct {
	object *objectValue
	isOne  smt.Term
}

// arrayPeer is objectPeer for an array at one time.
type arrayPeer struct {
	snapshot *arraySnapshot
	isOne    smt.Term
}

// relate says that two values are one when a condition holds. What is read of an object or of an
// array later is compared then.
func (prover *prover) relate(isOne smt.Term, one, other value, text string) {
	if !canDiffer(&one, &other) {
		return
	}

	if one.mayBeAbsent() || other.mayBeAbsent() {
		absent, otherAbsent := absentTerm(one), absentTerm(other)
		prover.assume([]smt.Term{implies(isOne, smt.Equal(absent, otherAbsent))}, text)

		isOne = smt.And(isOne, smt.Not(absent))
	}

	switch {
	case one.isScalar():
		prover.assume([]smt.Term{implies(isOne, smt.Equal(one.term, other.term))}, text)
	case one.object != nil:
		prover.relateObjects(isOne, one.object, other.object)
	default:
		prover.relateArrays(isOne, one.array.snapshot, other.array.snapshot, text)
	}
}

// relateObjects compares the fields that were read of two objects, and every one that is read
// from now on.
func (prover *prover) relateObjects(isOne smt.Term, one, other *objectValue) {
	for _, name := range slices.Sorted(maps.Keys(one.cache)) {
		if len(other.cache[name]) > settings.EmptyLength {
			prover.compareFieldWith(
				objectPeer{object: other, isOne: isOne}, name, prover.orderedField(one, name, nil), one.label)
		}
	}

	one.peers = append(one.peers, objectPeer{object: other, isOne: isOne})
	other.peers = append(other.peers, objectPeer{object: one, isOne: isOne})
}

// compareField compares a field that was just read with that of the objects that can be the
// same one.
func (prover *prover) compareField(object *objectValue, name string, read value) {
	for _, peer := range object.peers {
		prover.compareFieldWith(peer, name, read, object.label)
	}
}

func (prover *prover) compareFieldWith(peer objectPeer, name string, read value, label string) {
	if len(peer.object.cache[name]) > settings.EmptyLength {
		known := prover.orderedField(peer.object, name, nil)
		prover.relate(peer.isOne, read, known, label+"."+name+": the same field of the same object")
	}
}

// relateArrays is relateObjects for the elements and the length of two arrays.
func (prover *prover) relateArrays(isOne smt.Term, one, other *arraySnapshot, text string) {
	prover.assume([]smt.Term{implies(isOne, smt.Equal(one.length, other.length))}, text)

	if one.literal || other.literal {
		return
	}

	for index := range one.read {
		prover.compareWith(arrayPeer{snapshot: other, isOne: isOne}, one, text, &one.read[index])
	}

	one.peers = append(one.peers, arrayPeer{snapshot: other, isOne: isOne})
	other.peers = append(other.peers, arrayPeer{snapshot: one, isOne: isOne})
}

// place gives an arbitrary element of an array an index.
func (prover *prover) place(snapshot *arraySnapshot, label string, read *readElement) {
	if read.index != nil {
		return
	}

	index := elementIndex{
		term: prover.freshVariable(smt.Float), text: "...", position: notUnrolling, isLiteral: false,
	}
	read.index = &index

	prover.assume(
		[]smt.Term{implies(read.inBounds, index.isIn(snapshot.length))}, label+": an element is at an index",
	)
}
