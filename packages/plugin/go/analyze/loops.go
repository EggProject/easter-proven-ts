package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// loopSlot is one part of the state a loop carries from one iteration to the
// next: the value of a binding, or whether it is undefined.
type loopSlot struct {
	label string
	// state is the constant the slot holds at the start of an iteration.
	state smt.Term
	// initial is the value when the loop starts.
	initial smt.Term
	// next is the value at the end of the body.
	next smt.Term
	// isElement marks an arbitrary element of an array.
	isElement bool
}

// loopBinding is a variable or a field that the loop assigns, with the slots of its value and
// of whether it is undefined.
type loopBinding struct {
	symbol *shimast.Symbol
	// field is the field of an object that the loop changes, or nil for a variable.
	field  *carriedField
	name   string
	value  int
	absent int
}

// candidate is a predicate over the state of a loop that may be invariant.
type candidate struct {
	// element is what the candidate says about one element of an array, for one about every
	// element, or nil.
	element *smt.Term
	text    string
	term    smt.Term
}

// span is a range of positions in a list of the prover.
type span struct {
	start int
	end   int
}

// loop is what the prover keeps about a loop: its state, the invariant it
// inferred, and the clauses for Spacer.
type loop struct {
	node       *shimast.Node
	stateNames map[string]bool
	// before is the state of the bindings when the loop starts.
	before *sharedMap[*shimast.Symbol, value]
	// guard is the loop condition evaluated at the start of an iteration
	// (for, while), or nil.
	guard     *smt.Term
	location  string
	kind      string
	guardText string
	// length is the length of the array a for...of, forEach or reduce iterates, when it
	// stays the same, and count the number of iterations before the current one. A prover
	// looks at them only when it looks for more invariants.
	length   *smt.Term
	count    *smt.Term
	slots    []loopSlot
	bindings []loopBinding
	// lists are the arrays that the loop changes.
	lists []carriedList
	// unknown are the carried bindings that are not numbers, strings or
	// booleans: they are unknown in the loop and after it.
	unknown    []*shimast.Symbol
	candidates []candidate
	kept       []candidate
	dropped    []candidate
	entryPath  []smt.Term
	endPath    []smt.Term
	// hypothesesBefore is the number of hypotheses when the loop starts.
	hypothesesBefore int
	// stateStart is the number of declarations before the state constants.
	stateStart int
	// stateEnd is the number of declarations after the state constants: the
	// constants a candidate may mention.
	stateEnd int
	// bodyHypotheses is the number of hypotheses at the end of the body.
	bodyHypotheses int
	// previous is the slot of the element of the iteration before, or notFound (followElements).
	previous int
}

// loopSpecification describes a loop to runLoop.
type loopSpecification struct {
	// iteration runs one iteration (binds the element and runs the body) and reports
	// whether every path through it stopped. advance runs what follows the body, also after
	// a continue, or is nil.
	iteration func() bool
	advance   func()
	// iterated is the array whose elements the iterations get, when it is known, and length
	// its length when no iteration changes it.
	iterated *arrayHandle
	length   *smt.Term
	// element is the arbitrary element that the iteration got, when it got one.
	element *value
	node    *shimast.Node
	// body is where a continue goes on, or nil.
	body  *shimast.Node
	guard *shimast.Node
	kind  string
	// lengthBefore is the length of an array that the callback of a method can change: it is
	// not called for what is added behind it.
	lengthBefore *smt.Term
	// unrollReason says why the loop is not written out iteration by iteration, or is "".
	unrollReason string
	carried      []*shimast.Symbol
	// guardAfterBody marks do...while, whose condition follows the body.
	guardAfterBody bool
	// isEndless marks for (;;), which only a jump leaves.
	isEndless bool
	// changes is set when an iteration can change an object, run is what the code of the loop
	// can have done since the epoch before it, which is entered.
	changes bool
	run     codeRun
	entered int
}

// startLoopEpoch starts a new epoch for a loop that can change an object. What is known about the
// variables outside the function ends, too: an iteration can write them, or none can have run.
func (prover *prover) startLoopEpoch(specification *loopSpecification) {
	prover.forgetOutside()

	if specification.changes {
		prover.startsRun(specification.entered, specification.run)
	}
}

// canChange reports whether the code of a loop is not proven to leave every
// object as it is: a function that runs between two iterations, after an await
// or a yield, can change them, too.
func (analyzer *Analyzer) canChange(code *shimast.Node) bool {
	if !analyzer.ownership || waits(code) {
		return true
	}

	reader := analyzer.groupsOf(code)
	if reader.others {
		return true
	}

	for _, group := range reader.symbols {
		if group != nil && group.root().changed {
			return true
		}
	}

	return false
}

// changesInCallback reports whether an argument is a function that can change an
// object when it runs.
func (analyzer *Analyzer) changesInCallback(argument *shimast.Node) bool {
	callback := skipOuter(argument)
	if !isFunctionExpression(callback) {
		return false
	}

	if !analyzer.ownership {
		return true
	}

	disturbed := analyzer.effectsOf(callback).disturbed

	return !disturbed.changesNothing()
}

// waits reports whether other code can run before the code has ended.
func waits(code *shimast.Node) bool {
	switch {
	case code.Kind == shimast.KindAwaitExpression, code.Kind == shimast.KindYieldExpression, isAwaitUsing(code),
		code.Kind == shimast.KindForOfStatement && code.AsForInOrOfStatement().AwaitModifier != nil:
		return true
	case shimast.IsFunctionLike(code):
		return false
	default:
		return code.ForEachChild(waits)
	}
}

// runLoop executes a loop, and reports whether no path goes on behind it: the state it carries
// becomes new constants, the body runs once for an arbitrary iteration, an invariant over the
// state is inferred (Houdini) and assumed, and the state after the loop is the one that a false
// condition or a break leaves.
func (prover *prover) runLoop(specification *loopSpecification) bool {
	specification.changes = prover.analyzer.canChange(specification.node)
	specification.entered, specification.run = prover.epoch, prover.runOf(specification.node)

	if prover.canUnroll(specification) {
		return prover.runUnrolled(specification)
	}

	position := prover.unrolledPosition
	prover.unrolledPosition = notUnrolling

	defer func() { prover.unrolledPosition = position }()

	loopsBefore := len(prover.loops)

	if len(specification.carried) > settings.EmptyLength {
		prover.assumeAllAwaited()
	}

	var (
		current *loop
		exit    loopExit
	)

	prover.carryingLoops++

	prover.runRepeated(specification.node, func() {
		current = prover.startLoop(specification)
		exit = prover.runMainIteration(current, specification)
	})

	prover.carryingLoops--

	prover.loops = append(prover.loops, current)

	if prover.carryingLoops == settings.EmptyLength {
		prover.inferInvariants(prover.loops[loopsBefore:])
	}

	return prover.leaveLoop(current, specification, &exit)
}

// runRepeated runs the code of a loop. When it gave an object from before the loop to
// a name of a weaker type, it runs again from the same state, until no other
// object is given away, and what the run before recorded is dropped: a later
// iteration sees the object as the one before left it. In a loop that changes no
// object, the weaker name breaks nothing. For an object that went into code the
// prover does not analyse, the ownership rules report the use in the next
// iteration.
func (prover *prover) runRepeated(code *shimast.Node, run func()) {
	before, path := prover.state, prover.path
	loops, obligations, leaving := len(prover.loops), len(prover.obligations), len(prover.leaving)
	observe, text := len(prover.observe), len(prover.hypothesisText)

	for exposed := len(prover.exposures); ; exposed = len(prover.exposures) {
		prover.state = before.copied()

		run()

		if !exposesOneOf(before, prover.exposures[exposed:]) || !prover.analyzer.canChange(code) {
			return
		}

		prover.path = path
		prover.loops, prover.obligations = prover.loops[:loops], prover.obligations[:obligations]
		prover.observe, prover.hypothesisText = prover.observe[:observe], prover.hypothesisText[:text]
		prover.leaving = prover.leaving[:leaving]
		prover.nextEpoch()
	}
}

// exposesOneOf reports whether one of the exposures gave an object that the
// variables of a state hold to a name of a weaker type.
func exposesOneOf(before *sharedMap[*shimast.Symbol, value], exposures []exposure) bool {
	exposed := exposedSince(exposures)
	if len(exposed) == settings.EmptyLength {
		return false
	}

	wanted := &identitySearch{
		holds: func(reached *identity) bool { return exposed[reached] }, seen: nil, elements: true,
	}
	seen := map[visitedValue]bool{}

	for _, held := range before.entries() {
		if holdsIdentity(held, wanted, seen) {
			return true
		}
	}

	return false
}

// exposedSince are the objects that were exposed after the exposures were noted.
func exposedSince(exposures []exposure) map[*identity]bool {
	exposed := map[*identity]bool{}

	for _, noted := range exposures {
		if noted.aliasedSince == notExposed && noted.object.aliasedSince != notExposed {
			exposed[noted.object] = true
		}
	}

	return exposed
}

// holdsIdentity reports whether a value is, can be or holds a wanted object. An array
// also holds the elements of the arrays that it got them from, as in
// [...load().filter(isOpen)].
// Several values can hold one object, so each is searched once: the ways to it
// double with every condition and every literal that names it twice.
func holdsIdentity(current value, wanted *identitySearch, seen map[visitedValue]bool) bool {
	if current.object != nil && current.object.merged != nil {
		return slices.ContainsFunc(current.object.choices(), func(choice *objectValue) bool {
			return holdsIdentity(objectOf(choice), wanted, seen)
		})
	}

	if !firstVisit(seen, current) {
		return false
	}

	held := identityOf(current)

	return held != nil && wanted.findsAt(reachedIdentity{identity: held, elements: true}) ||
		slices.ContainsFunc(partsOfValue(current), func(part value) bool { return holdsIdentity(part, wanted, seen) })
}

// visitedValue is an object or an array that a walk has met, as the prover knows
// it there. One object can be known in several ways, which share its identity: a
// literal has no type, and the variable it was assigned to gives it one.
type visitedValue struct {
	object *objectValue
	array  *arrayHandle
}

func visitOf(current value) visitedValue {
	return visitedValue{object: current.object, array: current.array}
}

// firstVisit reports whether a walk meets a value for the first time, and
// records that it did. What is no known object is new every time.
func firstVisit(seen map[visitedValue]bool, current value) bool {
	visit := visitOf(current)
	if seen[visit] {
		return false
	}

	if identityOf(current) != nil {
		seen[visit] = true
	}

	return true
}

// loopExit is how a loop is left: by its condition, with the values of the carried bindings
// and the path then, or by a break.
type loopExit struct {
	values []value
	lists  []*arraySnapshot
	path   []smt.Term
	breaks []leftPath
	// first is the number of paths that were noted before the loop.
	first  int
	isLeft bool
}

// startLoop makes the carried bindings new constants and records where the
// loop starts.
func (prover *prover) startLoop(specification *loopSpecification) *loop {
	started := prover.startParts(specification)
	current := &loop{
		node:             specification.node,
		stateNames:       map[string]bool{},
		before:           nil,
		guard:            nil,
		guardText:        "",
		location:         prover.analyzer.location(prover.file, specification.node),
		kind:             specification.kind,
		length:           nil,
		count:            nil,
		slots:            nil,
		previous:         notFound,
		bindings:         nil,
		lists:            nil,
		unknown:          nil,
		candidates:       nil,
		kept:             nil,
		dropped:          nil,
		entryPath:        prover.path,
		endPath:          nil,
		hypothesesBefore: len(prover.hypotheses),
		stateStart:       len(prover.declarations),
		stateEnd:         settings.EmptyLength,
		bodyHypotheses:   settings.EmptyLength,
	}

	prover.startIterations(current, specification)
	current.before = prover.state.copied()

	for _, symbol := range specification.carried {
		prover.carry(current, symbol, current.before.at(symbol))
	}

	prover.carryParts(current, specification, &started)

	if prover.strong {
		prover.countIterations(current, specification)
		prover.followElements(current, specification)
	}

	current.stateEnd = len(prover.declarations)

	return current
}

// startIterations starts the epoch of the iterations of a loop. An array that an earlier iteration
// can have changed is a part of the state: only a run from the start shows how long it is.
func (prover *prover) startIterations(current *loop, specification *loopSpecification) {
	if specification.iterated == nil || !specification.changes {
		prover.startLoopEpoch(specification)

		return
	}

	before := prover.snapshotOf(specification.iterated).length
	prover.startLoopEpoch(specification)

	if length := prover.snapshotOf(specification.iterated).length; length.Text != before.Text {
		addConstants(current.stateNames, length)
	}
}

// carry makes one carried binding part of the state: a number, string or
// boolean gets constants for its value and for whether it is undefined; any
// other value is unknown in the loop and after it.
func (prover *prover) carry(current *loop, symbol *shimast.Symbol, initial value) {
	if !initial.isScalar() {
		prover.state.set(symbol, unknownValue())
		current.unknown = append(current.unknown, symbol)

		return
	}

	name := symbol.Name()
	valueState := prover.freshVariable(initial.term.Sort)
	absentState := prover.freshVariable(smt.Boolean)
	current.stateNames[valueState.Text], current.stateNames[absentState.Text] = true, true

	current.bindings = append(current.bindings, loopBinding{
		symbol: symbol, field: nil, name: name, value: len(current.slots), absent: len(current.slots) + singleArgument,
	})
	current.slots = append(
		current.slots,
		loopSlot{state: valueState, initial: initial.term, next: valueState, label: name, isElement: false},
		loopSlot{
			state:     absentState,
			initial:   absentTerm(initial),
			next:      absentState,
			label:     name + absentSuffix,
			isElement: false,
		},
	)

	carried := scalarValue(valueState)
	prover.state.set(symbol, carried.withAbsent(absentState))
	prover.observe = append(
		prover.observe,
		smt.Observed{Label: name + " (at the start of an iteration)", Term: valueState},
	)
}

// runMainIteration runs the body once from the state constants and records the state at its
// end, and returns how the loop is left.
func (prover *prover) runMainIteration(current *loop, specification *loopSpecification) loopExit {
	first := len(prover.leaving)
	exit := loopExit{
		values: nil, lists: nil, path: current.entryPath, isLeft: !specification.isEndless, breaks: nil, first: first,
	}

	prover.step(specification)

	if specification.guard != nil && !specification.guardAfterBody {
		guard := prover.condition(specification.guard)
		prover.leaveWhen(current, &exit, guard)

		current.guard, current.guardText = &guard, nodeText(prover.file, specification.guard)
	} else if exit.isLeft {
		exit.values, exit.lists = prover.carriedValues(current), prover.carriedLists(current)
	}

	prover.startsCounted(current)

	stopped := prover.runBody(specification, current.entryPath, first)

	switch {
	case specification.guardAfterBody && stopped:
		exit.isLeft = false
	case specification.guardAfterBody:
		prover.leaveWhen(current, &exit, prover.condition(specification.guard))
	default:
	}

	current.endPath, current.bodyHypotheses = prover.path, len(prover.hypotheses)
	if stopped {
		current.endPath = []smt.Term{smt.BooleanLiteral(false)}
	}

	for _, binding := range current.bindings {
		next := prover.nextValue(current, binding)
		current.slots[binding.value].next, current.slots[binding.absent].next = next.term, absentTerm(next)
	}

	current.endsWithElement(specification.element)
	prover.endLists(current)

	exit.breaks = prover.takenTo(specification.node, first)

	return exit
}

// leaveWhen notes that a loop is left when its condition is false, and goes on where it is true.
func (prover *prover) leaveWhen(current *loop, exit *loopExit, guard smt.Term) {
	exit.values, exit.lists = prover.carriedValues(current), prover.carriedLists(current)
	exit.path = appendTerm(prover.path, smt.Not(guard))
	exit.isLeft = guard.Text != settings.TrueText
	prover.path = appendTerm(prover.path, guard)
}

// carriedValues are the values of the carried bindings at the current place.
func (prover *prover) carriedValues(current *loop) []value {
	values := make([]value, len(current.bindings))
	for index, binding := range current.bindings {
		values[index] = prover.carriedValue(binding)
	}

	return values
}

// runBody runs the body of an iteration up to its end, where a continue goes on, too, and what
// follows it. It reports whether no path comes there. The paths noted after the first ones left
// statements of the loop. A constant of the body has another value in each iteration, so what
// one of them shows about an error (errorNames) is not known in the next.
func (prover *prover) runBody(specification *loopSpecification, base []smt.Term, first int) bool {
	errorNames := maps.Clone(prover.errorNames)
	defer func() { prover.errorNames = errorNames }()

	if prover.goOnAfter(specification.body, base, first, prover.endOf(specification.iteration)) {
		return true
	}

	if specification.advance != nil {
		specification.advance()
	}

	return false
}

// nextValue is the value of a carried binding at the end of the body, as a
// number, string or boolean of its sort.
func (prover *prover) nextValue(current *loop, binding loopBinding) value {
	next := prover.carriedValue(binding)
	sort := current.slots[binding.value].state.Sort

	if !next.isScalar() || next.term.Sort != sort {
		unknown := prover.opaqueValue(sort, binding.name+" (assigned a value the prover does not analyse in a loop)")
		unknown.absent = next.absent

		if !next.isKnown() && !next.mayBeAbsent() {
			// Nothing is known about the value, also not whether there is one.
			absent := prover.opaqueValue(smt.Boolean, binding.name+" is undefined (assigned in a loop)").term
			unknown.absent = &absent
		}

		return unknown
	}

	return next
}

// leaveLoop goes on behind a loop, and reports whether no path does. Whether the last iteration
// left the loop, with a break or for a place further out, is not known, so a new constant stands
// for it: what an arbitrary iteration says about that holds beside the run that comes to the end.
func (prover *prover) leaveLoop(current *loop, specification *loopSpecification, exit *loopExit) bool {
	ends := make([]leftPath, settings.EmptyLength, len(exit.breaks)+singleArgument)
	further := prover.leftFurther(exit.first)
	isLeftEarly := len(exit.breaks)+len(further) > settings.EmptyLength

	var broken smt.Term

	if isLeftEarly {
		broken = prover.freshVariable(smt.Boolean)
		current.stateNames[broken.Text] = true
	}

	for _, left := range further {
		left.path = current.brokenPath(broken, left.path)
	}

	for _, left := range exit.breaks {
		left.end.state = current.stateBehind(current.valuesIn(left.end.state))
		left.path = current.brokenPath(broken, left.path)
		ends = append(ends, left)
	}

	if exit.isLeft {
		if isLeftEarly {
			exit.path = current.brokenPath(smt.Not(broken), exit.path)
		}

		ends = append(ends, prover.leaveByCondition(current, specification, exit))
	}

	if len(ends) == settings.EmptyLength {
		prover.path = current.entryPath

		return true
	}

	prover.goOnWith(current.entryPath, ends)
	prover.nameEnd(current)

	return false
}

// leftFurther are the paths noted after the first ones that left a loop for a place further out.
// One of code that can throw has a constant of its own, which says whether it did.
func (prover *prover) leftFurther(first int) []*leftPath {
	var further []*leftPath

	for index := range prover.leaving[first:] {
		if left := &prover.leaving[first+index]; left.thrown == nil {
			further = append(further, left)
		}
	}

	return further
}

// brokenPath is a path through a loop with a condition at its start: whether an iteration left
// the loop.
func (current *loop) brokenPath(broken smt.Term, path []smt.Term) []smt.Term {
	return slices.Concat(current.entryPath, []smt.Term{broken}, path[len(current.entryPath):])
}

// nameEnd puts one name in the place of what the ends of a loop say, when there are several: the
// path through many loops would otherwise hold the ends of all loops before it.
func (prover *prover) nameEnd(current *loop) {
	ended := prover.path[len(current.entryPath):]
	if len(ended) != singleArgument || prover.meetings[ended[settings.FirstElement].Text] == nil {
		return
	}

	name := prover.freshVariable(smt.Boolean)
	current.stateNames[name.Text] = true
	prover.meetings[name.Text] = prover.meetings[ended[settings.FirstElement].Text]
	prover.hypotheses = append(prover.hypotheses, implies(name, ended[settings.FirstElement]))
	prover.path = appendTerm(current.entryPath, name)
}

// leaveByCondition is the path behind a loop whose condition is false, or whose array has no more
// elements.
func (prover *prover) leaveByCondition(current *loop, specification *loopSpecification, exit *loopExit) leftPath {
	prover.state = current.stateBehind(exit.values)
	prover.startLoopEpoch(specification)
	prover.leaveParts(current, specification, exit)
	prover.path = exit.path
	prover.lastElement(current, specification.iterated)
	prover.path = slices.Concat(exit.path, afterLast(current), prover.testedElements(current, specification))

	return prover.pathHere(nil)
}

// valuesIn are the values of the carried bindings in a state.
func (current *loop) valuesIn(state *sharedMap[*shimast.Symbol, value]) []value {
	values := make([]value, len(current.bindings))

	for index, binding := range current.bindings {
		if binding.field == nil {
			values[index] = state.at(binding.symbol)
		}
	}

	return values
}

// stateBehind is the state before a loop with other values of the carried bindings.
func (current *loop) stateBehind(values []value) *sharedMap[*shimast.Symbol, value] {
	state := current.before.copied()
	for index, binding := range current.bindings {
		if binding.field == nil {
			state.set(binding.symbol, values[index])
		}
	}

	for _, symbol := range current.unknown {
		state.set(symbol, unknownValue())
	}

	return state
}
