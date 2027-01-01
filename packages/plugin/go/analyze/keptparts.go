package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A write of another member and a method that only adds take no part out of an object, so a part that was
// there before them is there after them, too: groups[key] ??= []; groups[key].push(1); use(groups[key]).

// keptParts says of an epoch that the change which began it took no part away.
type keptParts struct {
	// before is the epoch before the change.
	before int
	// isReplaced is set when an object that leads to a part can be another one since.
	isReplaced bool
}

// partSearch looks for what an earlier epoch knows of one part. missing are the epochs that know nothing.
type partSearch struct {
	prover  *prover
	fresh   func() value
	missing map[int]bool
}

// partIn is the value of a part that was read or written in the epoch of its key, or in both branches that
// end there.
func (prover *prover) partIn(key partKey, fresh func() value) (value, bool) {
	search := partSearch{prover: prover, fresh: fresh, missing: map[int]bool{}}

	return search.find(key)
}

func (search *partSearch) find(key partKey) (value, bool) {
	key.epoch = search.prover.unchangedSince(key.epoch)
	if earlier, found := search.prover.partReads[key]; found {
		return earlier, true
	}

	if search.missing[key.epoch] {
		return unknownValue(), false
	}

	found, isFound := search.afterChange(key)
	if isFound {
		search.prover.partReads[key] = found
	} else {
		search.missing[key.epoch] = true
	}

	return found, isFound
}

// afterChange is what is known of a part by the change that began its epoch.
func (search *partSearch) afterChange(key partKey) (value, bool) {
	if kept, isKept := search.prover.keptParts[key.epoch]; isKept && (!kept.isReplaced || !key.isDeep) {
		return search.afterKept(key, kept.before)
	}

	if change := search.prover.changes[key.epoch]; change != nil && change.joined != nil {
		return search.afterJoin(key, change.joined)
	}

	return unknownValue(), false
}

// afterKept is a part after a change that took none away: it can be another one, and is missing only when it
// was missing before.
func (search *partSearch) afterKept(key partKey, before int) (value, bool) {
	earlier, found := search.find(key.in(before))
	if !found {
		return unknownValue(), false
	}

	current := search.fresh()
	if current.mayBeAbsent() {
		absent := smt.And(*current.absent, absentTerm(earlier))
		current.absent = &absent
	}

	return current, true
}

// afterJoin is a part behind the two branches of a condition.
func (search *partSearch) afterJoin(key partKey, joined *joinedEpochs) (value, bool) {
	whenTrue, foundTrue := search.find(key.in(joined.whenTrue))
	whenFalse, foundFalse := search.find(key.in(joined.whenFalse))

	if !foundTrue || !foundFalse {
		return unknownValue(), false
	}

	merged := chosenBy(joined.condition, whenTrue, whenFalse)
	if !merged.isKnown() {
		merged = search.fresh()
	}

	absent := smt.IfThenElse(joined.condition, absentTerm(whenTrue), absentTerm(whenFalse))
	merged.absent = &absent

	return merged, true
}

// keepsParts notes that a write of a member which began the current epoch took no part away.
func (prover *prover) keepsParts(before int, assigned *shimast.Node, stored value) {
	if !isMemberAccess(assigned) || isDeleted(assigned) || stored.mayBeAbsent() || stored.isUnchecked() ||
		!prover.writesOnly(assigned) {
		return
	}

	prover.keptParts[prover.epoch] = keptParts{before: before, isReplaced: true}
}

// writesOnly reports whether a write of a member runs no code, and does not shorten a list.
func (prover *prover) writesOnly(assigned *shimast.Node) bool {
	object := prover.value(assigned.Expression())
	isList := object.array != nil

	if name, found := prover.nameWritten(assigned); found {
		return name != lengthProperty && !prover.canRunSetter(assigned, object.object, name)
	}

	if isList && prover.analyzer.canNameLength(assigned.AsElementAccessExpression().ArgumentExpression) {
		return false
	}

	return (isList || prover.analyzer.indexesPresent(assigned.Expression())) &&
		len(prover.analyzer.memberIndex().kinds[setterMember]) == settings.EmptyLength
}

// keepsPartsOfCall is keepsParts for a method of the library that only adds to a list or a collection.
func (prover *prover) keepsPartsOfCall(before int, callee, declaration *shimast.Node) {
	if before == prover.epoch || !isStandardDeclaration(declaration) || !isMemberAccess(callee) {
		return
	}

	function := standardFunctionOf(declaration)
	adds := slices.Contains([]string{pushMethod, addMethod, setMethod}, function.name) &&
		slices.Contains(
			[]string{arrayTypeName, mapTypeName, setTypeName, weakMapTypeName, weakSetTypeName},
			function.owner,
		)

	if disturbed := prover.analyzer.disturbedByMethod(callee, function.name); adds && disturbed.changesNothing() {
		prover.keptParts[prover.epoch] = keptParts{before: before, isReplaced: false}
	}
}
