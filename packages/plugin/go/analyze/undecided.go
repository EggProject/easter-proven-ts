package analyze

import (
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

// undecidedArray is undecided for an array: one whose elements have a declared type keeps what
// this type says.
func (prover *prover) undecidedArray(known *arrayHandle, label, reason string) *arrayHandle {
	snapshot := prover.snapshotOf(known)
	if known.element == nil || snapshot.literal || known.identity.contractAt(prover.epoch) != nil {
		unknown := prover.unknownArray(label)
		unknown.snapshot = prover.unknownSnapshotBecause(label, reason, reason)

		return unknown
	}

	copied := *known
	copied.undecided = reason
	copied.snapshot = prover.shapedSnapshot(&copied, copied.element)

	return &copied
}

// undecidedResult is what a callback that the prover does not follow gives: a value of its
// declared type.
func (prover *prover) undecidedResult(declared *shape, label string, callback *shimast.Node) (value, []smt.Term) {
	result, facts := prover.freshValue(declared, label, callback)

	return prover.undecided(result, label, notInlined), facts
}
