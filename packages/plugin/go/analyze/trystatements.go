package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// executeTry runs a try statement. Its finally block runs on every path that leaves the try
// block and the catch block, and then each path goes on where it wanted to, unless the
// finally block leaves on its own (ECMAScript, TryStatement).
func (prover *prover) executeTry(statement *shimast.TryStatement) bool {
	if statement.FinallyBlock == nil {
		return prover.executeGuarded(statement)
	}

	base, first := prover.path, len(prover.leaving)

	prover.guarding++
	ended := prover.endOf(func() bool { return prover.executeGuarded(statement) })
	prover.guarding--

	exits := prover.taken(first, func(*leftPath) bool { return true })
	if len(exits) == settings.EmptyLength {
		return prover.executeBlock(statement.FinallyBlock) || ended == nil
	}

	return prover.executeFinally(statement.FinallyBlock, base, exits, ended)
}

// executeFinally runs a finally block once for all paths together, for its obligations and
// for the paths that left the block before with a jump, and then once more for the path that
// comes from the end of the block, or nil: what it knows does not depend on whether code threw.
func (prover *prover) executeFinally(
	block *shimast.Node, base []smt.Term, exits []leftPath, ended *leftPath,
) bool {
	ends := exits
	if ended != nil {
		ends = append(ends, *ended)
	}

	prover.goOnWith(base, ends)
	prover.path = appendTerm(base, prover.conditionsOf(base, withoutThrown(ends))...)
	start := len(prover.path)
	finallyStopped := prover.executeBlock(block)
	conditions := prover.path[start:]

	for index := range exits {
		if finallyStopped {
			prover.onlyWhen(&exits[index], smt.BooleanLiteral(false))
		} else {
			prover.onlyWhen(&exits[index], conditions...)
			prover.leaveThroughFinally(&exits[index], conditions)
		}
	}

	if ended == nil || finallyStopped {
		prover.path = base

		return true
	}

	return prover.executeAgain(ended, block)
}

// onlyWhen says that a path returns its value only when conditions hold: when the finally block
// ends. The caller sees the borrowed values as the block left them, and not as they were before.
func (prover *prover) onlyWhen(left *leftPath, conditions ...smt.Term) {
	for index := left.returned.start; index < left.returned.end; index++ {
		prover.obligations[index].path = appendTerm(prover.obligations[index].path, conditions...)
	}

	for index := left.borrowed.start; index < left.borrowed.end; index++ {
		prover.obligations[index].path = []smt.Term{smt.BooleanLiteral(false)}
	}
}

// leaveThroughFinally goes on with a path that the finally block interrupted, under the
// conditions with which the block ended.
func (prover *prover) leaveThroughFinally(left *leftPath, conditions []smt.Term) {
	here, path := prover.here(), prover.path
	through := *left
	prover.path = appendTerm(left.path, conditions...)
	through.end, through.path = prover.branching(), prover.path

	if left.borrowed.start < left.borrowed.end {
		through.borrowed.start = len(prover.obligations)
		prover.obligateBorrowedAtExit(left.statement)
		through.borrowed.end = len(prover.obligations)
	}

	prover.continueFrom(here)
	prover.path = path

	if left.target != nil {
		prover.leaving = append(prover.leaving, through)
	} else {
		prover.leave(&through)
	}
}

// executeAgain runs a block once more, from another path. Its obligations are those of the
// first time, which was on this path, too.
func (prover *prover) executeAgain(from *leftPath, block *shimast.Node) bool {
	obligations, observe, text := len(prover.obligations), len(prover.observe), len(prover.hypothesisText)
	leaving := len(prover.leaving)

	prover.startFrom(from.end)
	prover.path = from.path
	stopped := prover.executeBlock(block)

	prover.obligations = prover.obligations[:obligations]
	prover.observe, prover.hypothesisText = prover.observe[:observe], prover.hypothesisText[:text]
	prover.leaving = prover.leaving[:leaving]

	return stopped
}

// executeGuarded runs the try block and the catch block of a try statement. The catch block
// starts where the try block threw: at a throw, and wherever it ran code that can throw.
func (prover *prover) executeGuarded(statement *shimast.TryStatement) bool {
	if statement.CatchClause == nil {
		return prover.executeThrowing(statement.TryBlock)
	}

	base, first, exposed := prover.path, len(prover.leaving), len(prover.exposures)
	start := prover.branching()

	prover.guarding++
	stopped := prover.executeThrowing(statement.TryBlock)
	prover.guarding--

	ended := prover.pathHere(nil)
	thrown := prover.taken(first, func(left *leftPath) bool { return left.throws() })

	if len(thrown) == settings.EmptyLength {
		prover.executeUnreached(statement.CatchClause, start, base, exposed)
		prover.continueFrom(ended.end)
		prover.path = ended.path

		return stopped
	}

	caught := prover.executeCatch(statement.CatchClause, base, thrown, first)
	if !stopped {
		caught = append(caught, ended)
	}

	if len(caught) == settings.EmptyLength {
		prover.path = base

		return true
	}

	prover.goOnWith(base, caught)

	return false
}

// executeThrowing runs the try block of a try statement, and notes an exception at any place
// of it when it has code that can throw at a place the prover did not note.
func (prover *prover) executeThrowing(block *shimast.Node) bool {
	base, start, newest := prover.path, prover.branching(), prover.newestEpoch
	stopped := prover.executeBlock(block)

	if prover.hasUnseenThrow(block) {
		prover.throwSomewhere(block, start, base, newest)
	}

	return stopped
}

// executeCatch runs the catch block behind the paths that threw, and gives its end, or
// nothing when every path through it stops. Nobody knows whether code that can throw does:
// the obligations of the block hold for the case that it did, and only what goes on behind
// the block depends on it. The paths noted after the ones before left the try block itself.
func (prover *prover) executeCatch(
	clause *shimast.Node, base []smt.Term, thrown []leftPath, before int,
) []leftPath {
	prover.goOnWith(base, thrown)
	exact := prover.path
	prover.leaveWithoutThrow(before, smt.Not(smt.And(exact[len(base):]...)))
	first := len(prover.leaving)
	prover.path = appendTerm(base, prover.conditionsOf(base, withoutThrown(thrown))...)
	start := len(prover.path)
	prover.bindCaught(clause)

	var ends []leftPath

	if !prover.executeBlock(clause.AsCatchClause().Block) {
		ends = []leftPath{prover.pathHere(nil)}
		ends[settings.FirstElement].path = appendTerm(exact, prover.path[start:]...)
	}

	for index := range prover.leaving[first:] {
		left := &prover.leaving[first+index]
		left.path = appendTerm(exact, left.path[start:]...)
	}

	return ends
}

// leaveWithoutThrow says of the paths that left a try block with a jump or a return that no
// code of it threw: else they would have come to the catch block.
func (prover *prover) leaveWithoutThrow(first int, nothingThrown smt.Term) {
	for index := range prover.leaving[first:] {
		left := &prover.leaving[first+index]
		left.path = appendTerm(left.path, nothingThrown)
	}
}

// bindCaught binds the names of a pattern that takes the caught value apart.
func (prover *prover) bindCaught(clause *shimast.Node) {
	if caught := clause.AsCatchClause().VariableDeclaration; caught != nil &&
		caught.Name().Kind != shimast.KindIdentifier {
		prover.declarePattern(caught.AsVariableDeclaration(), unknownValue())
	}
}

// executeUnreached runs a catch block that nothing can reach: what it does never happens.
func (prover *prover) executeUnreached(clause *shimast.Node, start pathEnd, base []smt.Term, exposed int) {
	first, exposedBefore := len(prover.leaving), len(prover.exposures)
	exposedInTry := prover.takeExposuresBack(exposed)

	prover.startFrom(start)
	prover.path = appendTerm(base, smt.BooleanLiteral(false))
	prover.bindCaught(clause)
	prover.executeBlock(clause.AsCatchClause().Block)
	prover.leaving = prover.leaving[:first]
	prover.takeExposuresBack(exposedBefore)
	exposeAgain(exposedInTry)
}

// withoutThrown are the paths without the conditions that code that can throw did.
func withoutThrown(paths []leftPath) []leftPath {
	result := make([]leftPath, len(paths))

	for index, current := range paths {
		if thrown := current.thrown; thrown != nil {
			current.path = slices.DeleteFunc(slices.Clone(current.path), func(condition smt.Term) bool {
				return condition.Text == thrown.Text
			})
		}

		result[index] = current
	}

	return result
}

// canThrowHere notes that the code of an expression can have thrown: before it, the path and
// the epochs were those given. What the code changed until then is not known.
func (prover *prover) canThrowHere(node *shimast.Node, path []smt.Term, epoch, newest int) {
	prover.seenThrowing[node] = true
	current, ended := prover.branching(), prover.path

	prover.forgetSince(epoch, newest)
	prover.throwWith(path, nodeText(prover.file, node))
	prover.continueFrom(current)
	prover.path = ended
}

// throwSomewhere notes that a block can have thrown at any place, after any of its
// assignments.
func (prover *prover) throwSomewhere(block *shimast.Node, start pathEnd, base []smt.Term, newest int) {
	current, ended := prover.here(), prover.path

	prover.startFrom(start)
	prover.forgetSince(start.epoch, newest)
	prover.havoc(block, "assigned in a try block")
	prover.throwWith(base, "the try block")
	prover.continueFrom(current)
	prover.path = ended
}

// throwWith leaves with an exception that nobody knows of: whether what throws is asked for.
// An exception at the same place as the one before, with the same variables, is that one.
func (prover *prover) throwWith(path []smt.Term, what string) {
	if last := len(prover.leaving) - singleArgument; last >= settings.FirstElement {
		before := &prover.leaving[last]
		if before.thrown != nil && len(before.path) == len(path)+singleArgument &&
			commonLength(before.path, path) == len(path) && haveSameValues(before.end, prover.here()) {
			prover.forgetSince(before.end.epoch, before.end.newest)
			before.end = prover.branching()

			return
		}
	}

	thrown := prover.opaqueValue(smt.Boolean, "whether "+what+" threw").term
	prover.path = appendTerm(path, thrown)
	left := prover.pathHere(nil)
	left.thrown = &thrown
	prover.leaving = append(prover.leaving, left)
}

// haveSameValues reports whether the variables have the same values at two places.
func haveSameValues(first, second pathEnd) bool {
	for range first.state.differences(second.state) {
		return false
	}

	for range first.outside.differences(second.outside) {
		return false
	}

	return true
}
