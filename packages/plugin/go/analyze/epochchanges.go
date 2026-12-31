package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A write makes one field of one object new, and every other fact stays. The prover does not
// copy its facts into the epoch after the write: it notes what the write did, and a read in
// that epoch goes back to the epoch before unless the write can have changed what it reads.
// An epoch without a note is one in which everything can have changed.

// epochChange is what is new in an epoch: one of write, list, joined and run is set.
type epochChange struct {
	write  *fieldWrite
	list   *listChange
	joined *joinedEpochs
	run    *codeRun
	// before is the epoch before the write, the change of the list or the run.
	before int
}

// fieldWrite is a write of a field, or of a variable when it has no object: that changes no
// field, only what a getter gives that reads the variable (changesGetter). aliases are the
// conditions, one for each object asked for, under which it is the written one.
type fieldWrite struct {
	object  *objectValue
	aliases map[*identity]writtenCondition
	name    string
	stored  value
}

// joinedEpochs are the epochs in which the two branches of a condition ended.
type joinedEpochs struct {
	condition smt.Term
	whenTrue  int
	whenFalse int
}

// pathEnd is where a branch left the bindings and the objects. newest is the newest epoch then.
type pathEnd struct {
	state   *sharedMap[*shimast.Symbol, value]
	outside *sharedMap[*shimast.Symbol, value]
	epoch   int
	newest  int
}

// here is where the current path has come to.
func (prover *prover) here() pathEnd {
	return pathEnd{state: prover.state, outside: prover.outside, epoch: prover.epoch, newest: prover.newestEpoch}
}

// branching is here for a path that branches: what one branch does is not seen in the other.
func (prover *prover) branching() pathEnd {
	return pathEnd{
		state: prover.state.copied(), outside: prover.outside.copied(), epoch: prover.epoch, newest: prover.newestEpoch,
	}
}

// startFrom begins a branch where another one began, too. When the other one changed something, this
// one begins in an epoch of its own, which has the values of the start: what this branch exposes is
// not exposed since before the changes of the other one.
func (prover *prover) startFrom(start pathEnd) {
	prover.state, prover.outside, prover.epoch = start.state.copied(), start.outside.copied(), start.epoch

	if prover.newestEpoch != start.newest {
		prover.epoch = prover.reserveEpoch()
		prover.changes[prover.epoch] = &epochChange{
			write: nil, list: nil, run: nil, before: noEpoch,
			joined: &joinedEpochs{condition: smt.BooleanLiteral(true), whenTrue: start.epoch, whenFalse: start.epoch},
		}
	}
}

// continueFrom goes on where a path ended: the only one that does not stop.
func (prover *prover) continueFrom(end pathEnd) {
	prover.state, prover.outside, prover.epoch = end.state, end.outside, end.epoch
}

// followsWrites reports whether it is known what the current epoch changed.
func (prover *prover) followsWrites() bool {
	change := prover.changes[prover.epoch]

	return change != nil && change.run == nil
}

// joinPaths goes on after the two branches of a condition.
func (prover *prover) joinPaths(condition smt.Term, whenTrue, whenFalse pathEnd) {
	prover.state, prover.epoch = mergeState(condition, whenTrue.state, whenFalse.state), whenTrue.epoch
	prover.outside = mergeState(condition, whenTrue.outside, whenFalse.outside)

	if whenTrue.epoch != whenFalse.epoch {
		prover.epoch = prover.reserveEpoch()
		prover.changes[prover.epoch] = &epochChange{
			write: nil, list: nil, run: nil, before: noEpoch,
			joined: &joinedEpochs{condition: condition, whenTrue: whenTrue.epoch, whenFalse: whenFalse.epoch},
		}
	}
}

// forgetSince starts a new epoch when code that began in the epoch before, and with the newest
// epoch given, can have changed an object, also on a path that stopped or whose end is not known.
func (prover *prover) forgetSince(before, newest int) {
	if prover.newestEpoch != newest {
		prover.startsRun(before, prover.runSince(newest))
	}
}

// recordWrite notes that the current epoch differs from the one before only in a field.
func (prover *prover) recordWrite(before int, object *objectValue, name string, stored value) {
	prover.changes[prover.epoch] = &epochChange{
		write: &fieldWrite{object: object, name: name, stored: stored, aliases: map[*identity]writtenCondition{}},
		list:  nil, joined: nil, run: nil, before: before,
	}
}

// recordVariableWrite notes a write of a variable that a getter of the project can read: not one
// that only the function which declares it names.
func (prover *prover) recordVariableWrite(symbol *shimast.Symbol, variable string) {
	if _, isInside := prover.analyzer.usesInOwnFunction(symbol); isInside {
		return
	}

	if prover.analyzer.ownership && prover.analyzer.isReadByGetter(variable) {
		before := prover.epoch
		prover.nextOwnEpoch()
		prover.recordWrite(before, nil, variable, unknownValue())
	}
}

// isFollowedWrite reports whether a write of a field stores the value and does nothing else.
// A setter can stand behind the name, one of the project or one of the platform: the value
// of an HTMLInputElement is not always what was written. A literal has only fields.
func (prover *prover) isFollowedWrite(assigned *shimast.Node, object *objectValue, name string) bool {
	return object != nil && prover.analyzer.ownership && !prover.canRunSetter(assigned, object, name)
}

// canRunSetter reports whether a write of a field can run code, of the project or of the
// platform.
func (prover *prover) canRunSetter(assigned *shimast.Node, object *objectValue, name string) bool {
	if object != nil && prover.hasOwnField(object, name) {
		return false
	}

	return prover.analyzer.accessorEffects(assigned, name, setterMember) != nil ||
		(object == nil || !isPlainLiteral(object)) && prover.analyzer.isDeclaredOutside(name)
}

// forgetsOutside ends what is known about the variables outside the function when a write of a
// member can run other code.
func (prover *prover) forgetsOutside(assigned *shimast.Node) {
	object := prover.value(assigned.Expression())
	if object.array != nil {
		return
	}

	if name, found := prover.nameWritten(assigned); !found || prover.canRunSetter(assigned, object.object, name) {
		prover.forgetOutside()
	}
}

// noteUnknownWrite notes a write that can have run a setter, of the project or of the platform, or
// of which the object or the name is not known. It changes no object of this function that the
// expression cannot name. Nobody knows whether it changed what is read later, so a disproof does
// not rely on that.
func (prover *prover) noteUnknownWrite(before int, assigned *shimast.Node) {
	if prover.analyzer.ownership {
		run := unseenRun()
		run.isDoubtful = true
		run.isElsewhere = !prover.namesLocal(assigned.Expression())
		prover.changes[prover.epoch] = &epochChange{write: nil, list: nil, joined: nil, run: &run, before: before}
	}
}

// hasOwnField reports whether an object is a literal with a field of this name, and every
// accessor of the project under the name belongs to a class: the field hides it, whatever
// prototype the literal gets.
func (prover *prover) hasOwnField(object *objectValue, name string) bool {
	isOfClass := func(kind memberKind) bool {
		named := prover.analyzer.memberIndex().under(memberKey{name: name, kind: kind})

		return all(named, func(member memberFunction) bool {
			return member.declaration != nil && isAccessorKind(member.declaration.Kind) &&
				isClass(member.declaration.Parent)
		})
	}

	return isPlainLiteral(object) && all(object.choices(), func(choice *objectValue) bool {
		return slices.ContainsFunc(choice.literal, func(written objectField) bool { return written.name == name })
	}) && isOfClass(getterMember) && isOfClass(setterMember) && !prover.analyzer.changesAccessors()
}

// isPlainLiteral reports whether an object, or every object that a condition chooses from, is
// a literal without a prototype of its own.
func isPlainLiteral(object *objectValue) bool {
	return all(object.choices(), func(choice *objectValue) bool {
		return choice.isLiteral && !choice.hides && all(choice.literal, func(written objectField) bool {
			return written.name != prototypeName
		})
	})
}

// isOneObject reports whether a value is an object or an array that the prover follows: a name
// that reads it from a field names the same one.
func isOneObject(stored value) bool {
	return stored.object != nil && stored.object.merged == nil || stored.array != nil
}

// canBeStored is the value of a field as a read can give it back: an object keeps what its
// type says, because the read gives it a name of its own.
func canBeStored(stored *value) bool {
	return stored.isScalar() || isAlwaysAbsent(stored)
}

// isAlwaysAbsent reports whether a value is undefined.
func isAlwaysAbsent(current *value) bool {
	return !current.isKnown() && current.mayBeAbsent() && *current.absent == smt.BooleanLiteral(true)
}

// fieldReading reads one field of an object in the epochs before the current one.
type fieldReading struct {
	prover *prover
	object *objectValue
	node   *shimast.Node
	known  map[int]value
	name   string
	// runsGetter is set when a getter of the project can stand behind the name: what it gives
	// is not known after a write, and a disproof does not rely on it.
	runsGetter bool
}

// followedField is the value of a field that the writes since the last unknown change left,
// or false when the current epoch has no note.
func (prover *prover) followedField(object *objectValue, name string, node *shimast.Node) (value, bool) {
	if prover.changes[prover.epoch] == nil {
		return unknownValue(), false
	}

	if cached, found := prover.cachedField(object, name); found {
		return cached, true
	}

	reading := fieldReading{
		prover: prover, object: object, node: node, name: name, known: map[int]value{},
		runsGetter: prover.canRunGetter(name) && !prover.hasOwnField(object, name),
	}

	return reading.in(prover.epoch), true
}

// isReached reports whether other code can have written into an object, by an epoch, through a
// type without its conditions: that code left what its own type says, or nobody knows what.
func (current *identity) isReached(epoch int) bool {
	return current.stale(epoch) || current.contractAt(epoch) != nil
}

// isChangedInside reports whether code of other functions had such a way into an object when it
// ran, before an epoch. What the function itself writes is followed instead (epochChange).
func (prover *prover) isChangedInside(current *identity, epoch int) bool {
	return current.reaches(func(reached *identity) bool {
		return reached.contractAt(epoch) != nil ||
			reached.exposedSince != notExposed && prover.hasRunBetween(reached.exposedSince, epoch)
	})
}

// hasRunBetween reports whether code of other functions can have run after one epoch and until
// another one.
func (prover *prover) hasRunBetween(before, epoch int) bool {
	if epoch-before >= settings.MaximumFollowedChanges {
		return true
	}

	for between := before + followingEpoch; between <= epoch; between++ {
		if change := prover.changes[between]; change == nil || change.run != nil {
			return true
		}
	}

	return false
}

// isInsideReached reports whether nothing inside of a value is taken from its declared type
// any more. A number, a string or a boolean has no inside.
func isInsideReached(current value, epoch int) bool {
	switch {
	case current.object != nil:
		return all(current.object.choices(), func(choice *objectValue) bool {
			return choice.identity.isReached(epoch)
		})
	case current.array != nil:
		return current.array.identity.isReached(epoch)
	default:
		return true
	}
}

// canRunGetter reports whether a read of a name can give another value although nobody wrote
// a field with that name.
func (prover *prover) canRunGetter(name string) bool {
	return prover.analyzer.hasMember(memberKey{name: name, kind: getterMember})
}

func (reading *fieldReading) in(epoch int) value {
	if known, found := reading.known[epoch]; found {
		return known
	}

	read := reading.readIn(epoch)
	if reading.prover.isChangedInside(reading.object.identity, epoch) && !isInsideReached(read, epoch) {
		// The field holds the same object, and other code can have written into that one
		// through a name of the object around it.
		read = reading.standard(epoch)
	}

	reading.known[epoch] = read

	return read
}

func (reading *fieldReading) readIn(epoch int) value {
	if reading.object.identity.isTrustedIn(epoch) {
		return reading.trusted(epoch)
	}

	change := reading.prover.changes[epoch]

	switch {
	case change == nil || len(reading.known) >= settings.MaximumFollowedChanges:
		return reading.standard(epoch)
	case change.joined != nil:
		return reading.joined(epoch, change.joined)
	case change.run != nil:
		return reading.afterRun(epoch, change)
	default:
		return reading.afterWrite(epoch, change)
	}
}

// afterWrite is the field after a write of an array or of a field.
func (reading *fieldReading) afterWrite(epoch int, change *epochChange) value {
	switch {
	case change.list != nil && isListPart(reading.name):
		return reading.standard(epoch)
	case reading.runsGetter && reading.prover.analyzer.changesGetter(reading.name, change):
		return reading.doubtful(epoch)
	case change.write == nil || change.write.object == nil || change.write.name != reading.name:
		return reading.in(change.before)
	case reading.runsGetter:
		return reading.doubtful(epoch)
	default:
		return reading.written(epoch, change)
	}
}

// afterRun is the field after code that the prover did not follow.
func (reading *fieldReading) afterRun(epoch int, change *epochChange) value {
	switch {
	case !reading.runsGetter && reading.prover.outlasts(reading.object, reading.name, *change.run):
		return reading.in(change.before)
	case change.run.isDoubtful:
		return reading.doubtful(epoch)
	default:
		return reading.standard(epoch)
	}
}

// trusted is the field of an object from a variable that the function does not declare, when the
// function read the variable. Its type holds then, whatever was written before. What the
// function itself wrote can stand there too, so a disproof does not rely on the value.
func (reading *fieldReading) trusted(epoch int) value {
	if reading.isWrittenBefore(epoch) {
		return reading.doubtful(epoch)
	}

	return reading.standard(epoch)
}

// isWrittenBefore reports whether the function wrote a field with the name, and no other code
// ran between that and an epoch.
func (reading *fieldReading) isWrittenBefore(epoch int) bool {
	for range settings.MaximumFollowedChanges {
		change := reading.prover.changes[epoch]

		switch {
		case change == nil, change.run != nil && !reading.prover.outlasts(reading.object, reading.name, *change.run):
			return false
		case change.joined != nil && change.joined.whenTrue == change.joined.whenFalse:
			epoch = change.joined.whenTrue
		case change.joined != nil,
			change.write != nil && change.write.object != nil && change.write.name == reading.name:
			return true
		default:
			epoch = change.before
		}
	}

	return true
}

// isTrustedIn reports whether the function read the variable outside of it that holds an object
// in an epoch or later (identity.trustedIn).
func (current *identity) isTrustedIn(epoch int) bool {
	for around := current; around != nil; around = around.parent() {
		if around.trustedIn != noEpoch && epoch <= around.trustedIn {
			return true
		}
	}

	return false
}

// doubtful is the field after code that can have changed it, when nobody knows whether that code
// runs at all: neither its value nor whether it is there decides a disproof.
func (reading *fieldReading) doubtful(epoch int) value {
	read, label := reading.standard(epoch), reading.object.label+"."+reading.name
	if read.absent != nil && !isAlwaysAbsent(&read) {
		isAbsent := reading.prover.equalUnknown(scalarValue(*read.absent),
			label+" is undefined (other code, or another name, can have changed it)",
			label+": whether this code left a value")
		read.absent = &isAbsent.term
	}

	switch {
	case read.array != nil:
		return arrayOf(reading.prover.doubtedArray(read.array, label))
	case !read.isScalar():
		return reading.prover.unordered(read, label)
	default:
	}

	return reading.prover.equalUnknown(read, label+" (other code, or another name, can have changed it)",
		label+": the value that this code left")
}

// doubtedArray is an array of the same type as another one that nobody knows to be the same.
func (prover *prover) doubtedArray(held *arrayHandle, label string) *arrayHandle {
	unknown := prover.unknownArray(label)
	unknown.mutable = held.mutable
	// Whoever can write the one can write the other.
	unknown.identity.origins = []*identity{held.identity}
	unknown.identity.parentObject, unknown.identity.parentArray = held.identity.parentObject, held.identity.parentArray

	if !held.isExposed(prover.epoch) {
		unknown.element = held.element
	}

	unknown.snapshot = prover.doubtedSnapshot(unknown)

	return unknown
}

// standard is what the prover knows of the field in an epoch from the type of the object.
func (reading *fieldReading) standard(epoch int) value {
	var read value

	reading.prover.at(epoch, func() {
		read = reading.prover.typedField(reading.object, reading.name, reading.node)
	})

	return read
}

func (reading *fieldReading) joined(epoch int, joined *joinedEpochs) value {
	whenTrue, whenFalse := reading.in(joined.whenTrue), reading.in(joined.whenFalse)
	if joined.whenTrue == joined.whenFalse {
		return whenTrue
	}

	if merged := chosenBy(joined.condition, whenTrue, whenFalse); merged.isKnown() || isAlwaysAbsent(&merged) {
		return merged
	}

	return reading.standard(epoch)
}

// written is the field after a write of a field with its name: the stored value when the
// object is the written one, and the value before when it is another one. Where that is not
// known, it is one of the two.
func (reading *fieldReading) written(epoch int, change *epochChange) value {
	write := change.write
	written := reading.prover.isWritten(write, reading.object)
	same := written.same

	switch {
	case same == smt.BooleanLiteral(false):
		return reading.in(change.before)
	case same == smt.BooleanLiteral(true) && (canBeStored(&write.stored) || isOneObject(write.stored)):
		return write.stored
	case !canBeStored(&write.stored):
		return reading.standard(epoch)
	default:
	}

	read, before := reading.standard(epoch), reading.in(change.before)
	if !haveOneSort(read, before) || !haveOneSort(read, write.stored) {
		return read
	}

	// The type of the field holds, so a wrong value went into another object, but only where nobody
	// knows which one it was: in the object that is known to be the written one, a wrong value would
	// contradict the type, and a contradiction proves everything, also the write itself.
	reading.prover.assume([]smt.Term{equalWhen(written.guessed, read, write.stored)},
		reading.object.label+"."+reading.name+": the value before the write, or the written one")

	return mergeValue(same, write.stored, before)
}

// equalWhen says that a value is another one when a condition holds.
func equalWhen(condition smt.Term, read, other value) smt.Term {
	return implies(condition, smt.And(
		smt.Equal(absentTerm(read), absentTerm(other)),
		implies(smt.Not(absentTerm(read)), smt.Equal(read.term, other.term)),
	))
}

// haveOneSort reports whether two values are both a number, both a string or both a boolean.
func haveOneSort(first, second value) bool {
	return first.isScalar() && second.isScalar() && first.term.Sort == second.term.Sort
}

// when is the condition under which something holds for an object, where conditions can choose it
// from several ones: holds says it for each of them.
func (object *objectValue) when(holds func(choice *objectValue) smt.Term) smt.Term {
	conditions := map[*objectValue]smt.Term{}

	var conditionOf func(chosen *objectValue) smt.Term

	conditionOf = func(chosen *objectValue) smt.Term {
		if known, found := conditions[chosen]; found {
			return known
		}

		var condition smt.Term
		if merged := chosen.merged; merged != nil {
			condition = smt.IfThenElse(merged.condition, conditionOf(merged.whenTrue), conditionOf(merged.whenFalse))
		} else {
			condition = holds(chosen)
		}

		conditions[chosen] = condition

		return condition
	}

	return conditionOf(object)
}

// isWritten is the condition under which an object is the one that a write changed.
func (prover *prover) isWritten(write *fieldWrite, object *objectValue) writtenCondition {
	if known, found := write.aliases[object.identity]; found {
		return known
	}

	guesses := map[*objectValue]smt.Term{}
	written := writtenCondition{
		same: write.object.when(func(choice *objectValue) smt.Term {
			same, isGuess := prover.isSameObject(choice, object)
			guesses[choice] = smt.BooleanLiteral(false)

			if isGuess {
				guesses[choice] = same
			}

			return same
		}),
		guessed: write.object.when(func(choice *objectValue) smt.Term { return guesses[choice] }),
	}
	write.aliases[object.identity] = written

	return written
}

// writtenCondition is when an object is the one that a write changed: same is the condition, and
// guessed the part of it in which nobody knows whether two names stand for one object.
type writtenCondition struct {
	same    smt.Term
	guessed smt.Term
}

// isSameObject is the condition under which two names stand for one object, and whether nobody
// knows it. Two literals are two objects.
func (prover *prover) isSameObject(written, read *objectValue) (smt.Term, bool) {
	switch {
	case written.identity == read.identity:
		return smt.BooleanLiteral(true), false
	case written.isLiteral && read.isLiteral:
		return smt.BooleanLiteral(false), false
	default:
		return prover.opaqueValue(smt.Boolean, written.label+" and "+read.label+" are the same object").term, true
	}
}

// writeOf is what notes a write of a member in the epoch after it, given the epoch before.
func (prover *prover) writeOf(assigned *shimast.Node, stored value) func(before int) {
	object := prover.value(assigned.Expression())

	if assigned.Kind == shimast.KindElementAccessExpression && object.array != nil {
		index := prover.value(assigned.AsElementAccessExpression().ArgumentExpression)
		change := prover.elementWritten(object.array, index, prover.stored(stored))

		return func(before int) { prover.recordKnownChange(before, change) }
	}

	name, found := prover.nameWritten(assigned)
	if !found || !prover.isFollowedWrite(assigned, object.object, name) {
		return func(before int) { prover.noteUnknownWrite(before, assigned) }
	}

	held := prover.stored(stored)

	return func(before int) { prover.recordWrite(before, object.object, name, held) }
}

// nameWritten is the only name that a member access can write.
func (prover *prover) nameWritten(access *shimast.Node) (string, bool) {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return access.Name().Text(), true
	}

	return prover.analyzer.singleNameOfKey(access.AsElementAccessExpression().ArgumentExpression)
}

// isDeclaredOutside reports whether a file outside the project declares a member with a name.
// Behind it can stand a setter of the platform, which the file does not show.
func (analyzer *Analyzer) isDeclaredOutside(name string) bool {
	return slices.ContainsFunc(analyzer.memberIndex().foreign()[name], func(declaration *shimast.Node) bool {
		return !analyzer.isProjectFile(sourceFileOf(declaration))
	})
}
