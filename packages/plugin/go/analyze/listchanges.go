package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// listChange is a write of an element, or a call of a method of the library that changes an
// array. derive gives what the array has afterwards from what it had before, or is nil when only
// the type of the array says it.
type listChange struct {
	list   *arrayHandle
	derive func(earlier *earlierList) listContents
}

// listContents is what is known about an array after a change.
type listContents struct {
	at     func(index elementIndex) (value, bool)
	taken  *int
	order  *elementOrder
	length smt.Term
	parts  []arrayPart
	listed bool
}

// earlierList is an array as it was before a change.
type earlierList struct {
	prover   *prover
	handle   *arrayHandle
	snapshot *arraySnapshot
	epoch    int
}

func (prover *prover) earlierList(handle *arrayHandle, epoch int) *earlierList {
	return &earlierList{prover: prover, handle: handle, snapshot: prover.snapshotAt(epoch, handle), epoch: epoch}
}

// at is the element that an index had, undefined behind the end.
func (earlier *earlierList) at(index elementIndex) value {
	if parts := earlier.snapshot.parts; earlier.isListed() && index.isLiteral && index.position >= len(parts) {
		behind := unknownValue()

		return behind.withAbsent(smt.BooleanLiteral(true))
	}

	var element value

	earlier.prover.at(earlier.epoch, func() {
		element = earlier.prover.indexReadIn(earlier.snapshot, earlier.handle.label, index, nil)
	})

	return element
}

// isListed reports whether every element is known by its position.
func (earlier *earlierList) isListed() bool {
	return earlier.snapshot.literal && !hasSpread(earlier.snapshot.parts)
}

// recordListChange notes that the current epoch differs from the one before only in an array.
func (prover *prover) recordListChange(before int, change *listChange) {
	prover.changes[prover.epoch] = &epochChange{
		carried: nil,
		write:   nil,
		list:    change,
		joined:  nil,
		run:     nil,
		before:  before,
	}
}

// recordKnownChange is recordListChange for a change that can be nil, because nobody knows it.
func (prover *prover) recordKnownChange(before int, change *listChange) {
	if change != nil {
		prover.recordListChange(before, change)
	}
}

// recordCalledChange notes what a method of the library did to the array that it was called on.
// The library says what each of them does, so a disproof does not rely on a change that is not
// followed here.
func (prover *prover) recordCalledChange(before int, callee *shimast.Node, receiver value, change *listChange) {
	prover.recordKnownChange(before, change)

	started := prover.changes[prover.epoch]
	if started == nil || started.run == nil || receiver.array == nil || !isMemberAccess(callee) {
		return
	}

	if name, known := prover.analyzer.accessedName(callee); known && slices.Contains(arrayWriters(), name) {
		started.run.isDoubtful = true
	}
}

// followedSnapshot is what the writes since the last unknown change left of an array, or nil
// when the current epoch has no note.
func (prover *prover) followedSnapshot(handle *arrayHandle) *arraySnapshot {
	change := prover.changes[prover.epoch]
	if change == nil {
		return nil
	}

	switch {
	case change.joined != nil:
		return prover.joinedSnapshot(handle, change.joined)
	case change.run != nil && !change.run.keepsList(handle):
		return prover.snapshotAfterRun(handle, change)
	case change.run != nil, change.write != nil && !change.write.canBeList():
		return prover.snapshotAt(change.before, handle)
	case change.list == nil:
		return nil
	default:
		return prover.snapshotAfterChange(handle, change)
	}
}

// snapshotAfterChange is what is known of an array after a change of it, or of another one.
func (prover *prover) snapshotAfterChange(handle *arrayHandle, change *epochChange) *arraySnapshot {
	earlier := prover.earlierList(handle, change.before)

	if isSame := change.list.list.identity == handle.identity; isSame && change.list.derive != nil {
		contents := change.list.derive(earlier)

		return prover.snapshotWith(handle, &contents)
	}

	if change.list.list.identity.differs(handle.identity) {
		return earlier.snapshot
	}

	if change.list.derive == nil && change.list.list.identity == handle.identity {
		return nil
	}

	after := prover.doubtedSnapshot(handle)
	if change.list.list.identity.received && handle.identity.received {
		// A caller can give two arrays, and then this one is as long as before.
		prover.isAsLongAs(after, earlier.snapshot)
	}

	return after
}

// isAsLongAs says that a run is a real one in which an array of which nobody knows whether
// something changed it is as long as before. The length after is the last opaque value.
func (prover *prover) isAsLongAs(after, before *arraySnapshot) {
	witness := smt.Equal(after.length, before.length)
	prover.opaque[len(prover.opaque)-singleArgument].witness = &witness
}

// snapshotAfterRun is what is known after code that can have changed an array: nil after code
// that nobody sees.
func (prover *prover) snapshotAfterRun(handle *arrayHandle, change *epochChange) *arraySnapshot {
	carried, found := change.carried.list(handle.identity)

	switch {
	case found:
		return carried
	case change.run.isDoubtful:
		return prover.snapshotAfterDoubt(handle, change)
	case change.carried != nil:
		return change.carried.noted(prover.nextSnapshot(handle, handle.isExposed(prover.epoch)))
	default:
		return nil
	}
}

// snapshotAfterDoubt is what is known after code of which nobody knows whether it runs at all.
// When nothing else ran, a run in which the array is as long as before is a real one.
func (prover *prover) snapshotAfterDoubt(handle *arrayHandle, change *epochChange) *arraySnapshot {
	if !change.run.isAlone {
		return prover.doubtedSnapshot(handle)
	}

	before := prover.snapshotAt(change.before, handle)
	after := prover.doubtedSnapshot(handle)
	prover.isAsLongAs(after, before)

	return after
}

// doubtedSnapshot is what is known about an array that code can have changed of which nobody
// knows that it did.
func (prover *prover) doubtedSnapshot(handle *arrayHandle) *arraySnapshot {
	length := prover.opaqueValue(smt.Float, handle.label+".length (another name can have changed the array)").term
	prover.assume([]smt.Term{lengthFact(length)}, handle.label+".length: the length of an array")

	return prover.snapshotWith(
		handle,
		&listContents{length: length, at: nil, parts: nil, taken: nil, listed: false, order: nil},
	)
}

// canBeList reports whether the written object can be an array under a type with only this
// field: { length: number }.
func (write *fieldWrite) canBeList() bool {
	return write.object != nil && isListPart(write.name) && !isPlainLiteral(write.object)
}

// isListPart reports whether a name is that of the length or of an element of an array.
func isListPart(name string) bool { return name == lengthProperty || isPositionName(name) }

// isPositionName reports whether a name is that of an element of an array.
func isPositionName(name string) bool {
	position, parseError := strconv.Atoi(name)

	return parseError == nil && position >= settings.FirstElement
}

// joinedSnapshot is what is known about an array after the two branches of a condition.
func (prover *prover) joinedSnapshot(handle *arrayHandle, joined *joinedEpochs) *arraySnapshot {
	whenTrue := prover.earlierList(handle, joined.whenTrue)
	whenFalse := prover.earlierList(handle, joined.whenFalse)

	if whenTrue.snapshot == whenFalse.snapshot {
		return whenTrue.snapshot
	}

	return prover.snapshotWith(handle, &listContents{
		length: smt.IfThenElse(joined.condition, whenTrue.snapshot.length, whenFalse.snapshot.length),
		at: func(index elementIndex) (value, bool) {
			return chosenBy(joined.condition, whenTrue.at(index), whenFalse.at(index)), true
		},
		parts: nil, taken: nil, listed: false, order: nil,
	})
}

// chosenBy is mergeValue that also joins undefined with a number, a string or a boolean.
func chosenBy(condition smt.Term, whenTrue, whenFalse value) value {
	absent := smt.IfThenElse(condition, absentTerm(whenTrue), absentTerm(whenFalse))

	switch {
	case isAlwaysAbsent(&whenTrue) && whenFalse.isScalar():
		whenFalse.absent = &absent

		return whenFalse
	case isAlwaysAbsent(&whenFalse) && whenTrue.isScalar():
		whenTrue.absent = &absent

		return whenTrue
	default:
		return mergeValue(condition, whenTrue, whenFalse)
	}
}

// snapshotWith is a snapshot of an array of which the length, and elements by their position,
// are known. Another element has the declared type, and a disproof does not rely on it.
func (prover *prover) snapshotWith(handle *arrayHandle, known *listContents) *arraySnapshot {
	if known.listed {
		return literalSnapshot(known.parts, known.taken, known.length)
	}

	declared := handle.element
	if handle.isExposed(prover.epoch) {
		declared = nil
	}

	after := arbitrarySnapshot(known.length, func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
		return prover.elementOfType(handle, declared, node, label)
	}, func(index elementIndex) (value, []smt.Term, bool) {
		if known.at == nil {
			return unknownValue(), nil, false
		}

		element, found := known.at(index)

		return element, nil, found && (element.isKnown() || element.mayBeAbsent())
	})
	after.order = known.order

	return after
}

// elementOfType is an element of an array of which only the declared type is known, or not
// even that.
func (prover *prover) elementOfType(
	handle *arrayHandle, declared *shape, node *shimast.Node, label string,
) (value, []smt.Term) {
	if declared == nil {
		return prover.opaqueOf(node, label+unknownElementReason), nil
	}

	element, facts := prover.freshValue(declared, label, node)
	adopt(element, nil, handle)

	if element.isScalar() {
		element = prover.unordered(element, label)
	}

	return element, facts
}

// listed are the contents of an array of which every element is known.
func listed(parts []arrayPart) listContents {
	return listContents{
		length: smt.Number(float64(len(parts))),
		at:     nil,
		parts:  parts,
		taken:  nil,
		listed: true,
		order:  nil,
	}
}

// partsOf are values as the elements of an array literal.
func (prover *prover) partsOf(values []value) []arrayPart {
	parts := make([]arrayPart, len(values))
	for index, element := range values {
		parts[index] = arrayPart{spread: nil, copied: nil, value: element, epoch: prover.epoch}
	}

	return parts
}

// elementWritten is the change that values[index] = stored makes, or nil when the key can be the
// name of a member. An index that is not known writes one of the elements, and no other object.
func (prover *prover) elementWritten(list *arrayHandle, index, stored value) *listChange {
	if !index.isScalar() || index.term.Sort != smt.Float || !prover.analyzer.ownership {
		return nil
	}

	if index.mayBeAbsent() {
		return &listChange{list: list, derive: nil}
	}

	place := indexOfTerm(index.term, "...")

	return &listChange{list: list, derive: func(earlier *earlierList) listContents {
		return earlier.withElement(place, stored)
	}}
}

// withElement are the contents of the array after a write of the element at an index. A number
// that is no index of an array writes a member with another name.
func (earlier *earlierList) withElement(index elementIndex, stored value) listContents {
	parts := earlier.snapshot.parts
	if position := index.position; earlier.isListed() && index.isLiteral && position <= len(parts) {
		written := slices.Clone(parts[:position])
		written = append(written, earlier.prover.partsOf([]value{stored})...)

		return listed(append(written, parts[min(position+singleArgument, len(parts)):]...))
	}

	length := earlier.snapshot.length
	isBehind := smt.And(
		index.isIn(smt.Number(longestLength)), smt.Compare(settings.GreaterOrEqual, index.term, length),
	)

	return listContents{
		length: smt.IfThenElse(isBehind, lengthened(index.term, singleArgument), length),
		at: func(asked elementIndex) (value, bool) {
			return chosenAt(asked, index.term, stored, func() value { return earlier.at(asked) }), true
		},
		parts: nil, taken: nil, listed: false, order: nil,
	}
}

// chosenAmong is the one of some values that stand side by side from a place on, or another one.
func chosenAmong(asked elementIndex, first smt.Term, placed []value, other value) value {
	for index, one := range placed {
		otherwise := other
		other = chosenAt(asked, calculated(addition, first, smt.Number(float64(index))), one, func() value {
			return otherwise
		})
	}

	return other
}

// chosenAt is one value when an index is a given one, and otherwise the value of other.
func chosenAt(asked elementIndex, given smt.Term, one value, other func() value) value {
	switch isHere := compared("===", asked.term, given); isHere.Text {
	case settings.TrueText:
		return one
	case settings.FalseText:
		return other()
	default:
		return chosenBy(isHere, one, other())
	}
}

// listChanges are the methods of an array that change it, and what each one leaves.
func listChanges() map[string]func(prover *prover, earlier *earlierList, arguments []value) listContents {
	moves := func(_ *prover, earlier *earlierList, _ []value) listContents { return keepsLength(earlier) }

	return map[string]func(prover *prover, earlier *earlierList, arguments []value) listContents{
		pushMethod: pushed, unshiftMethod: unshifted, popMethod: popped, shiftMethod: shifted,
		fillMethod: filled, spliceMethod: spliced,
		reverseMethod: moves, copyWithinMethod: moves, sortMethod: moves,
	}
}

// keepsLength is a change that moves elements: their number stays.
func keepsLength(earlier *earlierList) listContents {
	return listContents{length: earlier.snapshot.length, at: nil, parts: nil, taken: nil, listed: false, order: nil}
}

func pushed(prover *prover, earlier *earlierList, added []value) listContents {
	if earlier.isListed() {
		parts := appended(earlier.snapshot.parts, earlier.snapshot.taken, prover.partsOf(added)...)
		contents := listed(parts.elements)
		contents.taken = parts.taken

		return contents
	}

	length := earlier.snapshot.length

	return listContents{
		length: lengthened(length, len(added)),
		at: func(asked elementIndex) (value, bool) {
			return chosenAmong(asked, length, added, earlier.at(asked)), true
		},
		parts: nil, taken: nil, listed: false, order: nil,
	}
}

// lengthened is a length and a number of elements more.
func lengthened(length smt.Term, added int) smt.Term {
	if added == settings.EmptyLength {
		return length
	}

	return smt.Arithmetic(addition, length, smt.Number(float64(added)))
}

func unshifted(prover *prover, earlier *earlierList, added []value) listContents {
	if earlier.isListed() {
		return listed(slices.Concat(prover.partsOf(added), earlier.snapshot.parts))
	}

	return listContents{
		length: lengthened(earlier.snapshot.length, len(added)),
		at: func(asked elementIndex) (value, bool) {
			if asked.isLiteral && asked.position < len(added) {
				return added[asked.position], true
			}

			return chosenAmong(asked, smt.Number(settings.Zero), added, earlier.at(asked.movedBy(-len(added)))), true
		},
		parts: nil, taken: nil, listed: false, order: nil,
	}
}

// shortened is a length without one element. That of an empty array stays.
func shortened(length smt.Term) smt.Term {
	empty := smt.Number(shortestLength)

	return smt.IfThenElse(smt.Equal(length, empty), empty,
		smt.Arithmetic(settings.Subtraction, length, smt.Number(singleArgument)))
}

func popped(_ *prover, earlier *earlierList, _ []value) listContents {
	if parts := earlier.snapshot.parts; earlier.isListed() {
		return listed(parts[:max(len(parts)-singleArgument, settings.EmptyLength)])
	}

	return listContents{
		length: shortened(earlier.snapshot.length),
		at:     func(index elementIndex) (value, bool) { return earlier.at(index), true },
		parts:  nil, taken: nil, listed: false, order: nil,
	}
}

func shifted(_ *prover, earlier *earlierList, _ []value) listContents {
	if parts := earlier.snapshot.parts; earlier.isListed() {
		return listed(parts[min(singleArgument, len(parts)):])
	}

	return listContents{
		length: shortened(earlier.snapshot.length),
		at:     func(index elementIndex) (value, bool) { return earlier.at(index.movedBy(singleArgument)), true },
		parts:  nil, taken: nil, listed: false, order: nil,
	}
}

// filled is fill(stored), which writes every element. With a start or an end it keeps the length.
func filled(_ *prover, earlier *earlierList, arguments []value) listContents {
	contents := keepsLength(earlier)
	if len(arguments) == singleArgument {
		contents.at = func(elementIndex) (value, bool) { return arguments[settings.FirstElement], true }
	}

	return contents
}

// spliceCounts is the number of arguments of splice before the elements it adds.
const spliceCounts = 2

// areCounted reports whether the start and the count of splice are written as numbers.
func areCounted(arguments []value) bool {
	counts := arguments[:min(spliceCounts, len(arguments))]

	return len(counts) > settings.EmptyLength && all(counts, func(argument value) bool {
		_, found := literalIndex(argument)

		return argument.isScalar() && found
	})
}

// spliced is splice(start, count, ...added) for a start and a count that are written there. Without
// a count it removes every element from the start on.
func spliced(_ *prover, earlier *earlierList, arguments []value) listContents {
	start, _ := literalIndex(arguments[settings.FirstElement])
	length, from, removed := earlier.snapshot.length, smt.Number(float64(start)), smt.Number(longestLength)

	if len(arguments) >= spliceCounts {
		count, _ := literalIndex(arguments[singleArgument])
		removed = smt.Number(float64(count))
	}

	behind := smt.Arithmetic(settings.Subtraction, length, from)
	left := smt.IfThenElse(smt.Compare(settings.LessOrEqual, length, from), length,
		smt.IfThenElse(smt.Compare(settings.LessThan, behind, removed), from,
			smt.Arithmetic(settings.Subtraction, length, removed)))

	return listContents{
		length: lengthened(left, max(len(arguments)-spliceCounts, settings.EmptyLength)),
		at: func(index elementIndex) (value, bool) {
			if index.isLiteral && index.position < start {
				return earlier.at(index), true
			}

			return unknownValue(), false
		},
		parts: nil, taken: nil, listed: false, order: nil,
	}
}

// changedByMethod is the change that a call of a method of the library makes to an array, or
// nil when it is not followed.
func (prover *prover) changedByMethod(node, callee *shimast.Node, receiver value, arguments []value) *listChange {
	method := prover.followedMethod(node, callee, receiver)

	leaves, found := listChanges()[method]
	if !found || slices.ContainsFunc(node.Arguments(), isSpread) ||
		slices.ContainsFunc(node.Arguments(), prover.analyzer.isCallable) && method != pushMethod {
		return nil
	}

	added := make([]value, len(arguments))
	for index := range arguments {
		added[index] = prover.stored(arguments[index])
	}

	if method == spliceMethod && !areCounted(added) {
		return nil
	}

	return &listChange{list: receiver.array, derive: func(earlier *earlierList) listContents {
		contents := leaves(prover, earlier, added)
		prover.assumeLength(&contents, earlier.handle.label)

		return contents
	}}
}

// assumeLength adds that a length which was worked out from an earlier one is that of an array.
func (prover *prover) assumeLength(contents *listContents, label string) {
	if !contents.listed {
		prover.assume([]smt.Term{lengthFact(contents.length)}, label+".length: the length of an array")
	}
}

// followedMethod is the name of the method of the library that a call runs on a known array,
// and nothing else, or "".
func (prover *prover) followedMethod(node, callee *shimast.Node, receiver value) string {
	if !prover.analyzer.ownership {
		return ""
	}

	method := prover.libraryMethodCall(node, callee, receiver, len(node.Arguments()))
	if method == "" {
		return ""
	}

	disturbed := prover.analyzer.disturbedByMethod(callee, method)
	if !disturbed.changesNothing() ||
		prover.analyzer.libraryRuns([]*shimast.Node{callee.Expression()}, membersRunBy(method)...) {
		return ""
	}

	return method
}

// changesNoObject reports whether a call runs a function of the library that only reads: a
// method of an array that neither changes it nor runs a function, or one of the console that
// gets no object.
func (prover *prover) changesNoObject(node, callee, declaration *shimast.Node, receiver value) bool {
	const indexOfMethod, lastIndexOfMethod = "indexOf", "lastIndexOf"

	analyzer, arguments := prover.analyzer, node.Arguments()
	if slices.ContainsFunc(arguments, analyzer.canBeObject) {
		return false
	}

	switch method := prover.followedMethod(node, callee, receiver); method {
	case indexOfMethod, lastIndexOfMethod, sliceMethod:
		return true
	case joinMethod:
		return !analyzer.libraryRuns([]*shimast.Node{callee.Expression()}, convertedMember)
	default:
	}

	if !analyzer.ownership || !isStandardLibraryFile(sourceFileOf(declaration)) || !analyzer.isNamespace(callee) ||
		standardFunctionOf(declaration).owner != consoleTypeName {
		return false
	}

	disturbed := analyzer.disturbedByMethod(callee, standardFunctionOf(declaration).name)

	return disturbed.changesNothing() && !analyzer.libraryRuns(arguments, ownerKinds()[consoleTypeName]...)
}
