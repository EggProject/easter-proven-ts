package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// value is what the prover knows about the value of an expression: an SMT
// term for a number, string or boolean, an object with its fields, an array
// with its elements, or nothing (functions, values the prover does not
// analyse). absent is the boolean term under which the value is undefined
// (an element read past the end, a missing optional field, find without a
// match); its Text is empty when the value is never undefined. source is the
// expression of a value the prover does not analyse: it can be an object the
// function has another name for.
type value struct {
	object *objectValue
	array  *arrayHandle
	source *shimast.Node
	absent *smt.Term
	term   smt.Term
}

// isScalar reports whether the value is a known number, string or boolean.
func (current *value) isScalar() bool { return current.term.Text != "" }

// isKnown reports whether the value is a known scalar, object or array.
func (current *value) isKnown() bool {
	return current.isScalar() || current.object != nil || current.array != nil
}

func scalarValue(term smt.Term) value {
	var known value

	known.term = term

	return known
}

// unknownValue is a value the prover knows nothing about.
func unknownValue() value {
	var unknown value

	return unknown
}

func objectOf(object *objectValue) value {
	var known value

	known.object = object

	return known
}

func arrayOf(array *arrayHandle) value {
	var known value

	known.array = array

	return known
}

// noEpoch is the epoch of a value that does not change.
const noEpoch = -1

// absentValue is undefined.
func absentValue() value {
	undefined := unknownValue()
	always := smt.BooleanLiteral(true)
	undefined.absent = &always

	return undefined
}

// mayBeAbsent reports whether the value can be undefined.
func (current *value) mayBeAbsent() bool { return current.absent != nil }

// withAbsent is the value, undefined also when absent holds.
func (current *value) withAbsent(absent smt.Term) value {
	result := *current
	if current.mayBeAbsent() {
		absent = smt.Or(*current.absent, absent)
	}

	result.absent = &absent

	return result
}

// objectValue is an object: an object literal with its fields, an object of
// a declared shape whose fields carry their conditions (a parameter, the
// result of a call), one of two objects chosen by a condition, or an object
// the prover does not analyse.
type objectValue struct {
	// shape is the declared shape the object satisfies: the entry or exit check
	// of the function it comes from checked it.
	shape *shape
	// merged is set for one of two objects chosen by a condition.
	merged *mergedObject
	// cache keeps the fields read so far, each value with the epochs it holds in.
	cache map[string][]cachedField
	// peers are the objects that are this one when a condition holds (relateObjects).
	peers []objectPeer
	// identity is the runtime object, shared by the copies of the value.
	identity *identity
	// label names the object in messages: item, cart.items[].
	label string
	// undecided is why a disproof must not rely on the fields of the object, as
	// for an element of a sorted array, or "".
	undecided string
	// literal holds the fields of an object literal, in order.
	literal []objectField
	// epoch is when a mutable object literal was created; its fields are not
	// known after a later call or write.
	epoch int
	// isLiteral marks an object literal.
	isLiteral bool
	// hides marks an object literal that can have more fields than literal: it
	// has the fields of an object whose type does not show all of them.
	hides bool
	// mutable marks an object literal that can be changed through another
	// reference: one stored in another object or array.
	mutable bool
	// isInner marks an object literal that is written in another literal: this value is the
	// only one of it, until a variable gets the outer one (typeParts).
	isInner bool
}

// objectField is a field of an object literal.
type objectField struct {
	name  string
	value value
}

// cachedField is a field read before, and the epochs in which it is known to
// have the value: a mutable field is read again after a call or a write.
type cachedField struct {
	// constant are the epochs in which a readonly field has the value as long as
	// no reference that can write it exists, or nil.
	constant *epochRange
	value    value
	known    epochRange
}

// epochRange are the epochs from first to last.
type epochRange struct {
	first int
	last  int
}

func (current *epochRange) holds(epoch int) bool {
	return current.first <= epoch && epoch <= current.last
}

// cachedField is the value a field was read with for the current epoch.
func (prover *prover) cachedField(object *objectValue, name string) (value, bool) {
	for index := range object.cache[name] {
		cached := &object.cache[name][index]
		if cached.known.holds(prover.epoch) || cached.constant != nil && cached.constant.holds(prover.epoch) &&
			prover.keepsReadonly(object.identity, cached.known.last) {
			return cached.value, true
		}
	}

	return unknownValue(), false
}

// remember keeps the value of a field read in an epoch.
func (object *objectValue) remember(name string, read value, epoch int) {
	object.cache[name] = append(object.cache[name], cachedField{
		constant: nil, value: read, known: epochRange{first: epoch, last: epoch},
	})
}

// rememberReadonly is remember for a readonly field, which has the value since
// the last epoch in which it was known to have another one, for ever.
func (object *objectValue) rememberReadonly(name string, read value, epoch int) {
	first := firstEpoch

	for _, earlier := range object.cache[name] {
		if earlier.known.last < epoch {
			first = max(first, earlier.known.last+followingEpoch)
		}
	}

	object.cache[name] = append(object.cache[name], cachedField{
		constant: &epochRange{first: first, last: math.MaxInt}, value: read,
		known: epochRange{first: epoch, last: epoch},
	})
}

// forgetAfter ends what is known of the fields with an epoch: a callee can have
// changed them since.
func (object *objectValue) forgetAfter(epoch int) {
	for _, fields := range object.cache {
		for index := range fields {
			fields[index].known.last = min(fields[index].known.last, epoch)

			if constant := fields[index].constant; constant != nil {
				constant.last = min(constant.last, epoch)
			}
		}
	}
}

// mergedObject is whenTrue when condition holds, and whenFalse otherwise.
type mergedObject struct {
	whenTrue  *objectValue
	whenFalse *objectValue
	condition smt.Term
	// choices are the answer of objectValue.choices, once it was asked for.
	choices []*objectValue
}

// choices are the objects that conditions choose from, each of them once. They
// are in the order in which a walk through the conditions meets them.
func (object *objectValue) choices() []*objectValue {
	if object.merged == nil {
		return []*objectValue{object}
	}

	if object.merged.choices == nil {
		object.merged.choices = object.addChoices(nil, map[*objectValue]bool{})
	}

	return object.merged.choices
}

// addChoices adds the choices of an object that the walk did not visit yet.
func (object *objectValue) addChoices(choices []*objectValue, visited map[*objectValue]bool) []*objectValue {
	if visited[object] {
		return choices
	}

	visited[object] = true

	if object.merged == nil {
		return append(choices, object)
	}

	return object.merged.whenFalse.addChoices(object.merged.whenTrue.addChoices(choices, visited), visited)
}

func literalObject(fields []objectField, label string, epoch int) *objectValue {
	return &objectValue{
		isLiteral: true, literal: fields, hides: false, shape: nil, merged: nil, peers: nil,
		cache: map[string][]cachedField{}, label: label,
		epoch: epoch, mutable: false, isInner: false, identity: madeIdentity(), undecided: "",
	}
}

func shapedObject(declared *shape, label string) *objectValue {
	return &objectValue{
		shape: declared, label: label, isLiteral: false, hides: false, literal: nil, merged: nil, peers: nil,
		cache: map[string][]cachedField{},
		epoch: noEpoch, mutable: false, isInner: false, identity: newIdentity(), undecided: "",
	}
}

// metObject is an object of a declared type that the prover meets now.
func (prover *prover) metObject(declared *shape, label string) *objectValue {
	met := shapedObject(declared, label)
	prover.numbered(met.identity)

	return met
}

// unknownObject is an object whose fields the prover does not know.
func unknownObject(label string) *objectValue { return shapedObject(nil, label) }

// arrayHandle is an array value. Its snapshot is what the prover knows about
// its length and elements at one epoch: the snapshot of a mutable array is
// replaced after a call or a write, because the array could have changed.
type arrayHandle struct {
	// element is the declared shape of the elements, or nil for an array
	// literal.
	element *shape
	// given is the shape of the elements of an array that map, filter, flatMap
	// or toSorted made, or nil. Other references can hold these elements, but
	// not the array.
	given    *shape
	snapshot *arraySnapshot
	// identity is the runtime array, shared by the copies of the value.
	identity *identity
	// split is set for the result of split, and for an array that holds its
	// parts.
	split *splitResult
	label string
	// undecided is that of objectValue, for the length and the elements.
	undecided string
	epoch     int
	mutable   bool
	// isInner is that of objectValue, for an array.
	isInner bool
	// fresh marks a new array no other reference points to yet: an array
	// literal, or the result of map, filter or flatMap.
	fresh bool
}

// arraySnapshot is what the prover knows about an array at one epoch.
type arraySnapshot struct {
	element       func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term)
	indexed       map[string]*readElement
	at            func(index elementIndex) (value, []smt.Term, bool)
	order         *elementOrder
	taken         *int
	length        smt.Term
	quantified    []quantifiedFact
	read          []readElement
	peers         []arrayPeer
	parts         []arrayPart
	unplaced      int
	instantiating bool
	literal       bool
}

// literalSnapshot is what is known about an array with listed parts.
func literalSnapshot(parts []arrayPart, taken *int, length smt.Term) *arraySnapshot {
	listed := arbitrarySnapshot(length, nil, nil)
	listed.parts, listed.taken, listed.literal = parts, taken, true

	return listed
}

// arbitrarySnapshot is what is known about an array of which nothing was read.
func arbitrarySnapshot(
	length smt.Term,
	element func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term),
	at func(index elementIndex) (value, []smt.Term, bool),
) *arraySnapshot {
	return &arraySnapshot{
		element: element, indexed: map[string]*readElement{}, at: at, length: length, parts: nil, taken: nil,
		quantified: nil, read: nil, peers: nil, unplaced: settings.EmptyLength, instantiating: false, order: nil,
		literal: false,
	}
}

// arrayPart is a listed element or a spread array of an array literal.
type arrayPart struct {
	spread *arrayHandle
	// copied is what is known about the spread array when it was copied.
	copied *arraySnapshot
	value  value
	// epoch is when the literal copied the elements of the spread array.
	epoch int
}

// held is the element of a part, or the array it spreads.
func (part *arrayPart) held() value {
	if part.spread != nil {
		return arrayOf(part.spread)
	}

	return part.value
}

// readElement is an element read from an array and the condition under which
// it is an element (its index is in bounds).
type readElement struct {
	// index is where the element was read, or nil for an arbitrary element that was not
	// compared with another one yet.
	index    *elementIndex
	value    value
	inBounds smt.Term
	// isDerived is set when the elements that the array had before a change give the value.
	isDerived bool
}

// quantifiedFact holds for every element of an array when guard holds.
type quantifiedFact struct {
	holds func(element value) (smt.Term, bool)
	guard smt.Term
}

// What a message says about the length and about an element of an array that is
// not known.
const (
	unknownArrayReason   = " (an array the prover does not analyse)"
	unknownElementReason = " (an element of an array the prover does not analyse)"
)

// unknownSnapshot is a snapshot whose length and elements are not known.
func (prover *prover) unknownSnapshot(label string) *arraySnapshot {
	return prover.unknownSnapshotBecause(label, unknownArrayReason, unknownElementReason)
}

// unknownSnapshotBecause is unknownSnapshot whose length and elements are
// described by the reasons given.
func (prover *prover) unknownSnapshotBecause(label, lengthReason, elementReason string) *arraySnapshot {
	length := prover.opaqueValue(smt.Float, label+lengthSuffix+lengthReason).term

	return arbitrarySnapshot(length, func(node *shimast.Node, elementLabel string, _ smt.Term) (value, []smt.Term) {
		return prover.opaqueOf(node, elementLabel+elementReason), nil
	}, nil)
}

// mergeValue joins the values of a binding in the two branches of a condition.
func mergeValue(condition smt.Term, left, right value) value {
	merged := mergeKnown(condition, left, right)
	if left.mayBeAbsent() || right.mayBeAbsent() {
		combined := smt.IfThenElse(condition, absentTerm(left), absentTerm(right))
		merged.absent = &combined
	}

	merged.term.Mark = left.term.Mark | right.term.Mark

	return merged
}

// mergeObjects is whenTrue when condition holds, and whenFalse otherwise.
func mergeObjects(condition smt.Term, whenTrue, whenFalse *objectValue) *objectValue {
	if whenTrue == whenFalse {
		return whenTrue
	}

	merged := shapedObject(nil, whenTrue.label)
	merged.merged = &mergedObject{condition: condition, whenTrue: whenTrue, whenFalse: whenFalse, choices: nil}

	return merged
}

// absentTerm is the condition under which a value is undefined.
func absentTerm(current value) smt.Term {
	if current.mayBeAbsent() {
		return *current.absent
	}

	return smt.BooleanLiteral(false)
}

func mergeKnown(condition smt.Term, left, right value) value {
	switch {
	case left.array != nil && left.array == right.array:
		return arrayOf(left.array)
	case left.object != nil && right.object != nil:
		return objectOf(mergeObjects(condition, left.object, right.object))
	case !left.isScalar() || !right.isScalar() || left.term.Sort != right.term.Sort:
		return unknownValue()
	case left.term.Text == right.term.Text:
		return scalarValue(left.term)
	default:
		return scalarValue(smt.IfThenElse(condition, left.term, right.term))
	}
}

// partsOfValue are the values that an object or array literal was written with. An
// array that it spreads shares its elements with the literal, unless they are no
// objects.
func partsOfValue(current value) []value {
	var parts []value

	if current.object != nil {
		for index := range current.object.literal {
			parts = append(parts, current.object.literal[index].value)
		}
	}

	if current.array != nil {
		parts = append(parts, current.array.snapshot.objectParts()...)
	}

	return parts
}

// objectParts are the parts of an array literal that can hold an object.
func (snapshot *arraySnapshot) objectParts() []value {
	var parts []value

	for index := range snapshot.parts {
		part := &snapshot.parts[index]
		if part.spread == nil || part.spread.given == nil || !holdsNoObject(part.spread.given) {
			parts = append(parts, part.held())
		}
	}

	return parts
}
