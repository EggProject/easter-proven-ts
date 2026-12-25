package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// leavingPaths are the paths that left the code walked so far before its end:
// what they did still counts where they go on. Without them a value stored
// before a break would look untouched after the loop.
type leavingPaths struct {
	// exits joins the states at the statements that leave a try statement or a
	// nested function, or is nil when there was none.
	exits *ownershipState
	// jumps are the states at break and continue, in the order they were walked.
	jumps []jump
}

// jump is the state at a break or a continue. target is the node after which
// the path goes on: a loop, a switch, a labeled statement, or for continue the
// body of the loop.
type jump struct {
	target *shimast.Node
	state  *ownershipState
}

// joinedStates joins two states, of which each may be nil.
func joinedStates(first, second *ownershipState) *ownershipState {
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	default:
		return first.mergedWith(second)
	}
}

// all joins the states of all the paths, or is nil when there is none.
func (paths *leavingPaths) all() *ownershipState {
	joined := paths.exits
	for _, current := range paths.jumps {
		joined = joinedStates(joined, current.state)
	}

	return joined
}

// exit records the state at a return or a throw, and where a binding forgets
// the value that code in front of it, which can have thrown, left there.
func (walker *ownershipWalker) exit() {
	if walker.collecting > settings.EmptyLength {
		walker.leaving.exits = joinedStates(walker.leaving.exits, walker.state.copied())
	}
}

// jumps records a break or a continue.
func (walker *ownershipWalker) jumps(statement *shimast.Node) bool {
	if target := jumpTarget(statement); target != nil {
		walker.leaving.jumps = append(walker.leaving.jumps, jump{target: target, state: walker.state.copied()})
	}

	return true
}

// arrive joins the paths that go on after a node, and reports whether no path
// goes on there. stopped reports that the path through the node itself ended.
func (walker *ownershipWalker) arrive(target *shimast.Node, stopped bool) bool {
	var arrived *ownershipState

	remaining := make([]jump, settings.EmptyLength, len(walker.leaving.jumps))

	for _, current := range walker.leaving.jumps {
		if current.target == target {
			arrived = joinedStates(arrived, current.state)
		} else {
			remaining = append(remaining, current)
		}
	}

	walker.leaving.jumps = remaining

	switch {
	case arrived == nil:
		return stopped
	case stopped:
		walker.state = arrived.copied()
	default:
		walker.state = walker.state.mergedWith(arrived)
	}

	return false
}

// jumpTarget is the node after which the path of a break or a continue goes
// on.
func jumpTarget(statement *shimast.Node) *shimast.Node {
	goesOnAfter := isLeftByBreak
	if statement.Kind == shimast.KindContinueStatement {
		goesOnAfter = isContinued
	}

	for current := statement.Parent; current != nil && !shimast.IsFunctionLike(current); current = current.Parent {
		if !goesOnAfter(current, statement.Label()) {
			continue
		}

		if statement.Kind == shimast.KindContinueStatement {
			return current.Statement()
		}

		return current
	}

	return nil
}

// isLeftByBreak reports whether a break with a label, or without one when it
// is nil, inside a statement leaves that statement.
func isLeftByBreak(statement, label *shimast.Node) bool {
	if label == nil {
		return isLoop(statement) || statement.Kind == shimast.KindSwitchStatement
	}

	return isLabeled(statement, label)
}

// isContinued reports whether a continue inside a statement goes on with its
// next iteration.
func isContinued(statement, label *shimast.Node) bool {
	return isLoop(statement) && (label == nil || hasLabel(statement, label))
}

func isLabeled(statement, label *shimast.Node) bool {
	return statement.Kind == shimast.KindLabeledStatement &&
		statement.AsLabeledStatement().Label.Text() == label.Text()
}

// hasLabel reports whether label is one of the labels written before a loop.
func hasLabel(loop, label *shimast.Node) bool {
	for current := loop.Parent; current != nil && current.Kind == shimast.KindLabeledStatement; {
		if isLabeled(current, label) {
			return true
		}

		current = current.Parent
	}

	return false
}

// collected walks code whose returns and throws matter to the code after it,
// and gives the paths that left it.
func (walker *ownershipWalker) collected(walk func()) leavingPaths {
	outer := walker.leaving
	walker.leaving = leavingPaths{exits: nil, jumps: nil}
	walker.collecting++

	walk()

	inner := walker.leaving
	walker.collecting--
	walker.leaving = outer

	return inner
}

// walkNested walks a nested function, which can run here or not. Its returns
// end only itself, and what it declares is not seen outside of it: without
// forgetting it, the state would grow with every nested function, and each of
// them copies the state.
func (walker *ownershipWalker) walkNested(function *shimast.Node) {
	before := walker.state.copied()
	walker.bindArguments(function, walker.elementsGivenTo(function))
	paths := walker.collected(func() { walker.walkStatements(function.Body()) })
	walker.state = joinedStates(before.mergedWith(walker.state), paths.exits)

	for symbol := range walker.state.holders {
		if _, known := before.holders[symbol]; !known && declaredInside(symbol, function) {
			delete(walker.state.holders, symbol)
		}
	}
}

// declaredInside reports whether a name is declared in a function, among its
// parameters or in its body.
func declaredInside(symbol *shimast.Symbol, function *shimast.Node) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && function.Pos() <= declaration.Pos() && declaration.End() <= function.End()
}

// passOn adds the paths that leave an inner statement to those that leave the
// statement around it.
func (walker *ownershipWalker) passOn(paths leavingPaths) {
	if walker.collecting > settings.EmptyLength {
		walker.leaving.exits = joinedStates(walker.leaving.exits, paths.exits)
	}

	walker.leaving.jumps = append(walker.leaving.jumps, paths.jumps...)
}

// tryStatement walks a try statement. Any place in the block can throw, so the
// catch clause starts from the states before it, after it and where a path left
// it.
func (walker *ownershipWalker) tryStatement(node *shimast.Node) bool {
	statement := node.AsTryStatement()
	entered := walker.state.copied()
	stopped := false

	paths := walker.collected(func() {
		stopped = walker.statement(statement.TryBlock)
	})
	thrown := joinedStates(entered.mergedWith(walker.state), paths.all())

	if statement.CatchClause != nil {
		after := walker.state
		walker.state = thrown.copied()

		var caughtStopped bool

		caught := walker.collected(func() {
			caughtStopped = walker.catchClause(statement.CatchClause.AsCatchClause())
		})
		thrown = joinedStates(thrown.mergedWith(walker.state), caught.all())
		paths.exits = joinedStates(paths.exits, caught.exits)
		paths.jumps = append(paths.jumps, caught.jumps...)
		stopped = walker.either(stopped, after, caughtStopped)
	}

	if statement.FinallyBlock != nil {
		stopped = walker.finally(statement.FinallyBlock, &paths, thrown) || stopped
	}

	walker.passOn(paths)

	return stopped
}

func (walker *ownershipWalker) catchClause(clause *shimast.CatchClause) bool {
	if clause.VariableDeclaration != nil {
		walker.bindTo(clause.VariableDeclaration.Name(), nil)
	}

	return walker.statement(clause.Block)
}

// finally walks a finally block for the path that goes on after it, for the
// paths that jump out of the statement and for those that leave the function.
// The three are kept apart: what a path that returns stored is not stored in
// the code after the statement.
func (walker *ownershipWalker) finally(block *shimast.Node, paths *leavingPaths, thrown *ownershipState) bool {
	after := walker.state

	walker.state = thrown.copied()
	stopped := walker.statement(block)
	paths.exits = walker.state

	if len(paths.jumps) > settings.EmptyLength {
		walker.state = (&leavingPaths{exits: nil, jumps: paths.jumps}).all().copied()
		walker.statement(block)

		for index := range paths.jumps {
			paths.jumps[index].state = walker.state.copied()
		}
	}

	walker.state = after
	walker.statement(block)

	return stopped
}

// either joins the current state with the state of another path, without the
// one that ended, and reports whether both did.
func (walker *ownershipWalker) either(otherStopped bool, other *ownershipState, stopped bool) bool {
	switch {
	case stopped && !otherStopped:
		walker.state = other
	case otherStopped && !stopped:
	default:
		walker.state = other.mergedWith(walker.state)
	}

	return stopped && otherStopped
}

// switchStatement walks each clause from the state before the switch, and from
// the clause above when that one goes on into it.
func (walker *ownershipWalker) switchStatement(node *shimast.Node) bool {
	statement := node.AsSwitchStatement()
	walker.expression(statement.Expression)

	entered := walker.state.copied()

	var above *ownershipState

	for _, clause := range statement.CaseBlock.AsCaseBlock().Clauses.Nodes {
		if clause.Kind == shimast.KindCaseClause {
			walker.state = entered.copied()
			walker.expression(clause.Expression())
			entered = walker.state
		}

		walker.state = joinedStates(entered, above).copied()
		above = nil

		if !walker.statements(clause.Statements()) {
			above = walker.state
		}
	}

	walker.state = joinedStates(entered, above).copied()
	walker.arrive(node, false)

	return false
}

// labeledStatement walks a statement that a break can leave by its label.
func (walker *ownershipWalker) labeledStatement(node *shimast.Node) bool {
	return walker.arrive(node, walker.statement(node.AsLabeledStatement().Statement))
}

// loopBody walks the body of a loop once: an iteration that ended in it adds
// nothing to the next one, apart from the paths that continue.
func (walker *ownershipWalker) loopBody(body *shimast.Node) {
	before := walker.state.copied()
	if walker.arrive(body, walker.statement(body)) {
		walker.state = before
	}
}
