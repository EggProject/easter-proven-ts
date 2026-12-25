package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// value is what the prover knows about the value of an expression: an SMT
// term for a number, string or boolean, an object with its fields, an array
// with its elements, or nothing (functions, values the prover does not
// analyse). absent is the boolean term under which the value is undefined
// (an element read past the end, a missing optional field, find without a
// match); its Text is empty when the value is never undefined.
type value struct {
	object *objectValue
	array  *arrayHandle
	absent *smt.Term
	term   smt.Term
}

// isScalar reports whether the value is a known number, string or boolean.
func (current *value) isScalar() bool { return current.term.Text != "" }

// isKnown reports whether the prover has a term, an object or an array for the
// value.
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
	// identity is the runtime object, shared by the copies of the value.
	identity *identity
	// label names the object in messages: item, cart.items[].
	label string
	// literal holds the fields of an object literal, in order.
	literal []objectField
	// epoch is when a mutable object literal was created; its fields are not
	// known after a later call or write.
	epoch int
	// isLiteral marks an object literal.
	isLiteral bool
	// mutable marks an object literal that can be changed through another
	// reference: one stored in another object or array.
	mutable bool
	// unordered marks an element of a sorted array, whose fields a disproof
	// must not rely on.
	unordered bool
}

// objectField is a field of an object literal.
type objectField struct {
	name  string
	value value
}

// cachedField is a field read before, and the first and the last epoch in which
// it has the value: a mutable field is read again after a call or a write, a
// readonly field keeps its value.
type cachedField struct {
	value value
	first int
	last  int
}

// holdsIn reports whether the field has the value in an epoch.
func (cached *cachedField) holdsIn(epoch int) bool {
	return cached.first <= epoch && epoch <= cached.last
}

// cachedAt is the value a field was read with for an epoch.
func (object *objectValue) cachedAt(name string, epoch int) (value, bool) {
	for _, cached := range object.cache[name] {
		if cached.holdsIn(epoch) {
			return cached.value, true
		}
	}

	return unknownValue(), false
}

// remember keeps the value of a field read in an epoch.
func (object *objectValue) remember(name string, read value, epoch int) {
	object.cache[name] = append(object.cache[name], cachedField{value: read, first: epoch, last: epoch})
}

// rememberReadonly is remember for a readonly field, which has the value since
// the last epoch in which it was known to have another one, for ever.
func (object *objectValue) rememberReadonly(name string, read value, epoch int) {
	first := firstEpoch

	for _, earlier := range object.cache[name] {
		if earlier.last < epoch {
			first = max(first, earlier.last+followingEpoch)
		}
	}

	object.cache[name] = append(object.cache[name], cachedField{value: read, first: first, last: math.MaxInt})
}

// forgetAfter ends what is known of the fields with an epoch: a callee can have
// changed them since.
func (object *objectValue) forgetAfter(epoch int) {
	for _, fields := range object.cache {
		for index := range fields {
			fields[index].last = min(fields[index].last, epoch)
		}
	}
}

// mergedObject is whenTrue when condition holds, and whenFalse otherwise.
type mergedObject struct {
	whenTrue  *objectValue
	whenFalse *objectValue
	condition smt.Term
}

func literalObject(fields []objectField, label string, epoch int) *objectValue {
	return &objectValue{
		isLiteral: true, literal: fields, shape: nil, merged: nil, cache: map[string][]cachedField{}, label: label,
		epoch: epoch, mutable: false, identity: newIdentity(), unordered: false,
	}
}

func shapedObject(declared *shape, label string) *objectValue {
	return &objectValue{
		shape: declared, label: label, isLiteral: false, literal: nil, merged: nil, cache: map[string][]cachedField{},
		epoch: noEpoch, mutable: false, identity: newIdentity(), unordered: false,
	}
}

// unknownObject is an object whose fields the prover does not know.
func unknownObject(label string) *objectValue { return shapedObject(nil, label) }

// arrayHandle is an array value. Its snapshot is what the prover knows about
// its length and elements at one epoch: the snapshot of a mutable array is
// replaced after a call or a write, because the array could have changed.
type arrayHandle struct {
	// element is the declared shape of the elements, or nil for an array
	// literal.
	element  *shape
	snapshot *arraySnapshot
	// identity is the runtime array, shared by the copies of the value.
	identity *identity
	// split is set for the result of split, and for an array that holds its
	// parts.
	split   *splitResult
	label   string
	epoch   int
	mutable bool
	// fresh marks a new array no other reference points to yet: an array
	// literal, or the result of map, filter or flatMap.
	fresh bool
}

// arraySnapshot is what the prover knows about an array at one epoch.
type arraySnapshot struct {
	// element returns an arbitrary element, labelled label, and the facts it
	// satisfies; node, when not nil, has the type of an element. exists is the
	// condition under which the element is one of the array.
	element func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term)
	// indexed keeps the elements read at a literal index.
	indexed map[int]value
	// at returns the element at a literal index, and the facts it satisfies when
	// the index is in bounds, for an array whose elements are known by their
	// position; it is nil for any other array, and false for a position it does
	// not know.
	at     func(position int) (value, []smt.Term, bool)
	length smt.Term
	// parts are the listed elements and spread arrays of an array literal.
	parts []arrayPart
	// quantified are the facts every element satisfies when their guard holds
	// (every, some, includes, find).
	quantified []quantifiedFact
	// read are the elements read so far, which every new quantified fact
	// applies to.
	read []readElement
	// literal marks an array literal; parts lists all its elements.
	literal bool
}

// arrayPart is a listed element or a spread array of an array literal.
type arrayPart struct {
	spread *arrayHandle
	value  value
	// epoch is when the literal copied the elements of the spread array.
	epoch int
}

// readElement is an element read from an array and the condition under which
// it is an element (its index is in bounds).
type readElement struct {
	value    value
	inBounds smt.Term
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
	length := prover.opaqueValue(smt.Float, label+".length"+lengthReason).term

	return &arraySnapshot{
		length: length,
		element: func(node *shimast.Node, elementLabel string, _ smt.Term) (value, []smt.Term) {
			return prover.opaqueOf(node, elementLabel+elementReason), nil
		},
		indexed: map[int]value{}, parts: nil, quantified: nil, read: nil, at: nil, literal: false,
	}
}

// mergeValue joins the values of a binding in the two branches of a condition.
func mergeValue(condition smt.Term, left, right value) value {
	merged := mergeKnown(condition, left, right)
	if left.mayBeAbsent() || right.mayBeAbsent() {
		combined := smt.IfThenElse(condition, absentTerm(left), absentTerm(right))
		merged.absent = &combined
	}

	return merged
}

// mergeObjects is whenTrue when condition holds, and whenFalse otherwise.
func mergeObjects(condition smt.Term, whenTrue, whenFalse *objectValue) *objectValue {
	if whenTrue == whenFalse {
		return whenTrue
	}

	merged := shapedObject(nil, whenTrue.label)
	merged.merged = &mergedObject{condition: condition, whenTrue: whenTrue, whenFalse: whenFalse}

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
