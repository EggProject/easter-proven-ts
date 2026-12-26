package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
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

// exit records the state at a return or a throw.
func (walker *ownershipWalker) exit() {
	if walker.collecting > settings.EmptyLength {
		walker.leaving.exitsWith(walker.state)
	}
}

// exitsWith joins a state into those that leave. The joined state belongs to
// the paths alone, so it is changed in place: a copy for each of n statements
// that leave would make the walk of a function quadratic.
func (paths *leavingPaths) exitsWith(state *ownershipState) {
	if paths.exits == nil {
		paths.exits = state.copied()
	} else {
		paths.exits.add(state)
	}
}

// unnamedValue makes a name for a value that has none in the code. It is no
// symbol of TypeScript: nothing may be asked of it.
func (walker *ownershipWalker) unnamedValue() *shimast.Symbol {
	symbol := new(shimast.Symbol)
	walker.unnamed[symbol] = true

	return symbol
}

// leavesWith records the holders of the value a binding had before it got
// another one.
func (walker *ownershipWalker) leavesWith(symbol *shimast.Symbol, holders []*holder) {
	if walker.collecting == settings.EmptyLength {
		return
	}

	if walker.leaving.exits == nil {
		walker.leaving.exits = walker.state.emptied()
	}

	walker.leaving.exits.addHolders(symbol, holders)
}

// exitWith records the state at a return or a throw of a value. The value is
// still in use while the finally blocks around the statement run.
func (walker *ownershipWalker) exitWith(value *shimast.Node) {
	if walker.collecting > settings.EmptyLength {
		symbol, found := walker.pending[value]
		if !found {
			symbol = walker.unnamedValue()
			walker.pending[value] = symbol
		}

		walker.state.holders.set(symbol, listOf(walker.holdersOf(value)))
	}

	walker.exit()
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

	for symbol, holders := range before.holders.differences(walker.state.holders) {
		if holders.left == nil && (walker.unnamed[symbol] || declaredInside(symbol, function)) {
			walker.state.holders.remove(symbol)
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
	if walker.collecting > settings.EmptyLength && paths.exits != nil {
		walker.leaving.exitsWith(paths.exits)
	}

	walker.leaving.jumps = append(walker.leaving.jumps, paths.jumps...)
}

// tryStatement walks a try statement. Any place in the block can throw, so the
// catch clause starts from the states before it, after it and where a path left
// it.
func (walker *ownershipWalker) tryStatement(node *shimast.Node) bool {
	statement := node.AsTryStatement()

	var caught *shimast.CatchClause
	if statement.CatchClause != nil {
		caught = statement.CatchClause.AsCatchClause()
	}

	var last *lastCode
	if block := statement.FinallyBlock; block != nil {
		last = &lastCode{place: block, how: "the finally block", walk: func() bool { return walker.statement(block) }}
	}

	return walker.guarded(func() bool { return walker.statement(statement.TryBlock) }, caught, last)
}

// lastCode is code that runs however the code before it ends: a finally block,
// or what disposes the value of a using declaration.
type lastCode struct {
	walk func() bool
	// place is the node the code stands in, and how names the code in messages.
	place *shimast.Node
	how   string
}

// guarded walks code, the catch clause that gets what it throws, and the code
// that runs at last; caught and last can be nil.
func (walker *ownershipWalker) guarded(walk func() bool, caught *shimast.CatchClause, last *lastCode) bool {
	outer := walker.state.heldBy(walker.thrown)
	walker.state.holders.remove(walker.thrown)

	entered := walker.state.copied()
	abandoned := walker.abandoned
	walker.abandoned = map[*holder]startedUse{}
	stopped := false
	paths := walker.collected(func() { stopped = walk() })
	thrown := joinedStates(entered.mergedWith(walker.state), paths.all())

	walker.goesOnInto(thrown)
	maps.Copy(abandoned, walker.abandoned)
	walker.abandoned = abandoned

	if caught != nil {
		after := walker.state
		values := thrown.heldBy(walker.thrown)
		walker.forgetThrown(&paths, thrown, after)

		walker.state = thrown.copied()

		var caughtStopped bool

		inner := walker.collected(func() { caughtStopped = walker.catchClause(caught, values) })
		thrown = joinedStates(thrown.mergedWith(walker.state), inner.all())

		if inner.exits != nil {
			paths.exitsWith(inner.exits)
		}

		paths.jumps = append(paths.jumps, inner.jumps...)
		stopped = walker.either(stopped, after, caughtStopped)
	}

	if last != nil {
		stopped = walker.finally(last, &paths, thrown) || stopped
	}

	if escaping := unionOfHolders(outer, thrown.heldBy(walker.thrown)); len(escaping) > settings.EmptyLength {
		walker.state.holders.set(walker.thrown, listOf(escaping))
	}

	walker.passOn(paths)

	return stopped
}

// forgetThrown takes away what a catch clause has got: it does not leave the
// statement.
func (walker *ownershipWalker) forgetThrown(paths *leavingPaths, states ...*ownershipState) {
	if paths.exits != nil {
		states = append(states, paths.exits)
	}

	for _, current := range paths.jumps {
		states = append(states, current.state)
	}

	for _, state := range states {
		state.holders.remove(walker.thrown)
	}
}

// throws records what code can throw: the catch clause around it gets the
// value, or an error that holds it.
func (walker *ownershipWalker) throws(holders []*holder) {
	if len(holders) > settings.EmptyLength {
		walker.state.addHolders(walker.thrown, holders)
	}
}

func (walker *ownershipWalker) catchClause(clause *shimast.CatchClause, values []*holder) bool {
	if clause.VariableDeclaration != nil {
		walker.bindTo(clause.VariableDeclaration.Name(), values)
	}

	return walker.statement(clause.Block)
}

// finally walks a finally block for the path that goes on after it, for the
// paths that jump out of the statement and for those that leave the function.
// The three are kept apart: what a path that returns stored is not stored in
// the code after the statement. Inside another finally block they are joined
// and the block is walked once: apart, every level would multiply the walks of
// the levels inside it.
func (walker *ownershipWalker) finally(last *lastCode, paths *leavingPaths, thrown *ownershipState) bool {
	after := walker.state
	nested := walker.finishing > settings.EmptyLength

	walker.finishing++
	defer func() { walker.finishing-- }()

	walker.state = thrown.copied()

	stopped := walker.walksLast(last)
	paths.exits = walker.state

	if nested {
		for index := range paths.jumps {
			paths.jumps[index].state = paths.exits.copied()
		}

		walker.state = paths.exits.copied()

		return stopped
	}

	if len(paths.jumps) > settings.EmptyLength {
		walker.state = (&leavingPaths{exits: nil, jumps: paths.jumps}).all().copied()

		last.walk()

		for index := range paths.jumps {
			paths.jumps[index].state = walker.state.copied()
		}
	}

	walker.state = after

	last.walk()

	return stopped
}

// walksLast walks the code that runs at last and decides what a return or a
// throw before it still gives.
func (walker *ownershipWalker) walksLast(last *lastCode) bool {
	if last.walk() {
		walker.dropsPending(last)

		return true
	}

	walker.checksPending(last)

	return false
}

// checksPending reports the values a return or a throw gives that the code
// which runs at last moves: the caller gets them, too.
func (walker *ownershipWalker) checksPending(last *lastCode) {
	for _, value := range slices.SortedFunc(maps.Keys(walker.pending), byPosition) {
		holders := walker.state.heldBy(walker.pending[value])
		index := slices.IndexFunc(holders, func(current *holder) bool {
			record, moved := walker.state.moved.get(current)

			return moved && inside(record.at, last.place)
		})

		if index >= settings.FirstElement && !inside(value, last.place) {
			record := walker.state.moved.at(holders[index])
			walker.reportPending(value, last, &record)
		}
	}
}

// dropsPending forgets those values when no path through the code that runs at
// last goes on: its own return or throw takes the place of the others.
func (walker *ownershipWalker) dropsPending(last *lastCode) {
	for value, symbol := range walker.pending {
		if !inside(value, last.place) {
			walker.state.holders.remove(symbol)
		}
	}
}

func byPosition(first, second *shimast.Node) int { return cmp.Compare(first.Pos(), second.Pos()) }

func (walker *ownershipWalker) reportPending(value *shimast.Node, last *lastCode, record *moveRecord) {
	if walker.reported[value] || walker.summary != nil {
		return
	}

	walker.reported[value] = true
	walker.report(value, diagnostic.UsedAfterMove,
		nodeText(walker.file, value)+" leaves the function, and "+last.how+", which runs after that, moves it into "+
			record.into+" at "+record.location+record.stores,
		"let "+last.how+" have a new object with the same fields")
}

// changesPending records what a change can break, and reports a value a return gives that the code which runs at last
// changes through a type that does not keep its conditions: the proof of the
// returned value was made before.
func (walker *ownershipWalker) changesPending(node *shimast.Node, holders []*holder, declared *shape) {
	walker.loosens(node, holders, declared)

	if walker.finishing == settings.EmptyLength || walker.summary != nil || walker.function == nil {
		return
	}

	promised := walker.analyzer.returnedType(walker.function)
	if promised == nil || walker.analyzer.keepsConditions(declared, walker.analyzer.shapeOf(promised)) {
		return
	}

	for _, value := range slices.SortedFunc(maps.Keys(walker.pending), byPosition) {
		if sharesHolder(walker.state.heldBy(walker.pending[value]), holders) {
			walker.reportChangedPending(value, node)
		}
	}
}

func (walker *ownershipWalker) reportChangedPending(value, node *shimast.Node) {
	if walker.reported[value] || value.Parent.Kind != shimast.KindReturnStatement || inside(node, value.Parent) {
		return
	}

	walker.reported[value] = true
	walker.report(value, diagnostic.SecondHolder,
		nodeText(walker.file, value)+" is returned, and "+nodeText(walker.file, node)+" at "+
			walker.analyzer.location(walker.file, node)+
			", which runs after that, can change it in a way the type of the result does not allow",
		"change the object before it is returned, or return a new object with the same fields")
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

// switchStatement walks the values of the cases first: they run in their order
// until one fits, and all of them ran before the default clause does, wherever it
// stands. Each clause starts from the state after its value, and from the clause
// above when that one goes on into it.
func (walker *ownershipWalker) switchStatement(node *shimast.Node) bool {
	statement := node.AsSwitchStatement()
	walker.expression(statement.Expression)

	clauses := statement.CaseBlock.AsCaseBlock().Clauses.Nodes
	selected := walker.caseValues(clauses)
	unselected := walker.state

	var above *ownershipState

	for index, clause := range clauses {
		walker.state = joinedStates(selected[index], above).copied()
		above = nil

		if !walker.statements(clause.Statements()) {
			above = walker.state
		}
	}

	walker.state = joinedStates(unselected, above).copied()
	walker.arrive(node, false)

	return false
}

// caseValues walks the values of the cases, and returns the state in which each
// clause is entered when it is selected.
func (walker *ownershipWalker) caseValues(clauses []*shimast.Node) []*ownershipState {
	selected := make([]*ownershipState, len(clauses))

	for index, clause := range clauses {
		if clause.Kind == shimast.KindCaseClause {
			walker.expression(clause.Expression())
			selected[index] = walker.state.copied()
		}
	}

	for index := range selected {
		if selected[index] == nil {
			selected[index] = walker.state
		}
	}

	return selected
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
