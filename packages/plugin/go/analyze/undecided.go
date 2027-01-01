package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// undecided is a value of which only facts are known, and not which of the values with these
// facts it is, for the reason given: its facts still hold, and a disproof does not rely on it. A
// number, a text or a boolean is an unanalysed constant equal to it, and the parts of an object or
// an array are read the same way.
func (prover *prover) undecided(current value, label, reason string) value {
	switch {
	case current.isScalar():
		current = prover.equalUnknown(current, label+reason, label+reason)
	case current.object != nil:
		copied := *current.object
		copied.undecided = reason
		current.object = &copied
	case current.array != nil:
		current.array = prover.undecidedArray(current.array, label, reason)
	default:
	}

	if current.mayBeAbsent() {
		missing := prover.equalUnknown(scalarValue(*current.absent), label+" is undefined"+reason,
			label+" is undefined"+reason)
		current.absent = &missing.term
	}

	return current
}

// undecidedArray is undecided for an array: another name for it, whose length and elements are
// undecided values equal to those of the array.
func (prover *prover) undecidedArray(known *arrayHandle, label, reason string) *arrayHandle {
	snapshot := prover.snapshotOf(known)
	key := undecidedSnapshot{snapshot: snapshot, reason: reason}

	made, isMade := prover.undecidedSnapshots[key]
	if !isMade {
		made = prover.undecidedParts(snapshot, label, reason)
		prover.undecidedSnapshots[key] = made
	}

	copied := *known
	copied.undecided = reason
	copied.snapshot = made

	return &copied
}

// undecidedParts are the length and the elements of an array as undecided values.
func (prover *prover) undecidedParts(known *arraySnapshot, array, reason string) *arraySnapshot {
	length := array + ".length" + reason

	return &arraySnapshot{
		length: prover.equalUnknown(scalarValue(known.length), length, length).term,
		element: func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			element, facts := prover.elementOf(known, node, label, exists)

			return prover.undecided(element, label, reason), facts
		},
		at: func(position int) (value, []smt.Term, bool) {
			element, facts, isPlaced := known.placed(position)
			if !isPlaced {
				return unknownValue(), nil, false
			}

			return prover.undecided(element, array+"["+strconv.Itoa(position)+"]", reason), facts, true
		},
		indexed: map[int]value{}, parts: nil, taken: nil, quantified: nil, instantiating: false,
		read: nil, literal: false,
	}
}

// placed is the element at a position of which more is known than of an arbitrary element, and false
// for any other position.
func (snapshot *arraySnapshot) placed(position int) (value, []smt.Term, bool) {
	switch {
	case snapshot.literal && position < len(snapshot.parts) && !hasSpread(snapshot.parts[:position+singleArgument]):
		return snapshot.parts[position].value, nil, true
	case snapshot.at != nil:
		return snapshot.at(position)
	default:
		return unknownValue(), nil, false
	}
}

// undecidedSnapshot is what is known about an array at one time, and why it is undecided. An array
// that is read twice without a change between has the same length and the same elements both times.
type undecidedSnapshot struct {
	snapshot *arraySnapshot
	reason   string
}

// undecidedResult is what a callback that the prover does not follow gives: a value of its
// declared type.
func (prover *prover) undecidedResult(declared *shape, label string, callback *shimast.Node) (value, []smt.Term) {
	result, facts := prover.freshValue(declared, label, callback)

	return prover.undecided(result, label, notInlined), facts
}
