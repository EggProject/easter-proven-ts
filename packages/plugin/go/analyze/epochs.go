package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// followingEpoch is the distance between two epochs.
const followingEpoch = 1

// nextEpoch starts a new epoch: what is known about fields and elements that
// can be written holds only in the epoch it was read in.
func (prover *prover) nextEpoch() {
	prover.epoch = prover.reserveEpoch()
	prover.disturbed = true
}

// nextOwnEpoch is nextEpoch for code that runs no other: a write, which has the
// obligations of the type it writes through, or this.
func (prover *prover) nextOwnEpoch() {
	disturbed := prover.disturbed
	prover.nextEpoch()
	prover.disturbed = disturbed
}

// reserveEpoch is an epoch for code that runs beside the current one, such as a
// call of a callback that can change what it reads (see at).
func (prover *prover) reserveEpoch() int {
	prover.newestEpoch++

	return prover.newestEpoch
}

// callbackEpoch is when a call of the callback in an argument runs: in the
// current epoch, or in one of its own when the calls before it can have changed
// an object.
func (prover *prover) callbackEpoch(argument *shimast.Node) int {
	if prover.analyzer.changesInCallback(argument) {
		return prover.reserveEpoch()
	}

	return prover.epoch
}

// at evaluates code that ran in an earlier epoch: the callback of an array
// method sees the objects as they were when the method was called, also when the
// prover applies it to an element read later. A call inside it starts an epoch
// of its own, and what it changed is unknown from then on.
func (prover *prover) at(epoch int, evaluate func()) {
	if epoch == prover.epoch {
		evaluate()

		return
	}

	current, past, newest := prover.epoch, prover.past, prover.newestEpoch
	if !past {
		prover.present = current
	}

	prover.epoch, prover.past = epoch, true

	evaluate()

	prover.epoch, prover.past = current, past

	if prover.newestEpoch != newest {
		prover.nextEpoch()
	}
}

// inPresent evaluates code in the present epoch, also inside at: an object that two
// arrays share is the same object, whatever has changed it since.
func (prover *prover) inPresent(evaluate func()) {
	if !prover.past {
		evaluate()

		return
	}

	epoch := prover.epoch
	prover.epoch, prover.past = prover.present, false

	evaluate()

	prover.present, prover.epoch, prover.past = prover.epoch, epoch, true
}

// knownAt is what is known about an array in an epoch it was read in.
func (handle *arrayHandle) knownAt(epoch int) *arraySnapshot {
	if known, found := handle.identity.snapshots[epoch]; found {
		return known
	}

	return handle.snapshot
}

// snapshotAt is snapshotOf in an epoch.
func (prover *prover) snapshotAt(epoch int, handle *arrayHandle) *arraySnapshot {
	var known *arraySnapshot

	prover.at(epoch, func() { known = prover.snapshotOf(handle) })

	return known
}

// elementAsOf is elementWhen for the array as it was in an epoch: a copy has the
// elements its source had when the copy was made.
func (prover *prover) elementAsOf(
	epoch int,
	source *arrayHandle,
	node *shimast.Node,
	label string,
	exists smt.Term,
) (value, []smt.Term) {
	var (
		element value
		facts   []smt.Term
	)

	prover.at(epoch, func() { element, facts = prover.elementWhen(source, node, label, exists) })

	return element, facts
}
