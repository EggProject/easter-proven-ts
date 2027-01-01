package analyze

import (
	"maps"
	"slices"
	"strconv"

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
}

// loopBinding is a binding the loop assigns, with the slots of its value and
// of whether it is undefined.
type loopBinding struct {
	symbol *shimast.Symbol
	name   string
	value  int
	absent int
}

// candidate is a predicate over the state of a loop that may be invariant.
type candidate struct {
	text string
	term smt.Term
}

// span is a range of positions in a list of the prover.
type span struct {
	start int
	end   int
}

// unrolledIteration is the result of executing one more iteration from the
// start of the loop: the path so far and the state after it.
type unrolledIteration struct {
	path    []smt.Term
	state   []smt.Term
	observe []smt.Observed
}

// loop is what the prover keeps about a loop: its state, the invariant it
// inferred, and what the decision of an obligation that depends on the
// state needs (the clauses for Spacer, the unrolled iterations).
type loop struct {
	stateNames map[string]bool
	// before is the state of the bindings when the loop starts.
	before *sharedMap[*shimast.Symbol, value]
	// guard is the loop condition evaluated at the start of an iteration
	// (for, while), or nil.
	guard *smt.Term
	// iterationLength is the length of the array a for...of, forEach or
	// reduce iterates, when it is known.
	iterationLength *smt.Term
	location        string
	kind            string
	guardText       string
	// unrollReason says why bounded unrolling is not used, or is "".
	unrollReason string
	slots        []loopSlot
	bindings     []loopBinding
	// unknown are the carried bindings that are not numbers, strings or
	// booleans: they are unknown in the loop and after it.
	unknown    []*shimast.Symbol
	candidates []candidate
	kept       []candidate
	dropped    []candidate
	entryPath  []smt.Term
	endPath    []smt.Term
	unrolled   []unrolledIteration
	// node is the statement or the call, and inner are the loops that a round of it runs.
	// Both are set for a loop that is judged.
	node *shimast.Node
	// open is what is reported when the end of the loop stays unproven.
	open  *openLoop
	inner []*loop
	// hypothesesBefore is the number of hypotheses when the loop starts.
	hypothesesBefore int
	// stateStart is the number of declarations before the state constants.
	stateStart int
	// stateEnd is the number of declarations after the state constants: the
	// constants a candidate may mention.
	stateEnd int
	bodyEnd  int
	// bodyHypotheses is the number of hypotheses at the end of the body.
	bodyHypotheses int
	observeStart   int
	obligations    span
	// reads are the positions of what a round reads.
	reads span
	// unrolledHypotheses are the positions of the hypotheses that the unrolled
	// iterations made.
	unrolledHypotheses span
	// guardAfterBody marks do...while, whose condition follows the body.
	guardAfterBody bool
}

// loopSpecification describes a loop to runLoop.
type loopSpecification struct {
	// iteration runs one iteration (binds the element, runs the body and the
	// incrementor) and reports whether every path through it stopped.
	iteration       func() bool
	iterationLength *smt.Term
	node            *shimast.Node
	guard           *shimast.Node
	kind            string
	unrollReason    string
	carried         []*shimast.Symbol
	// guardAfterBody marks do...while, whose condition follows the body.
	guardAfterBody bool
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

// runLoop executes a loop: the state it carries becomes new constants, the
// body runs once for an arbitrary iteration, an invariant over the state is
// inferred (Houdini) and assumed, and the state after the loop is the state
// that a condition leaves when it is false.
func (prover *prover) runLoop(specification *loopSpecification) {
	specification.changes = prover.analyzer.canChange(specification.node)
	specification.entered, specification.run = prover.epoch, prover.runOf(specification.node)

	loopsBefore, readByIndex, depth := len(prover.loops), prover.readByIndex, len(prover.running)

	if len(specification.carried) > settings.EmptyLength {
		prover.assumeAllAwaited()

		prover.carryingLoops++
		defer func() { prover.carryingLoops-- }()
	}

	var (
		current *loop
		exit    loopExit
	)

	prover.runRepeated(specification.node, func() {
		prover.readByIndex = false
		current = prover.startLoop(specification)
		prover.enterLoop(current, specification.node, depth)
		exit = prover.runMainIteration(current, specification)
	})

	switch {
	case len(prover.loops) > loopsBefore:
		current.unrollReason = "the loop contains another loop"
	case prover.readByIndex && current.unrollReason == "":
		current.unrollReason = readsByIndex
	default:
	}

	prover.readByIndex = prover.readByIndex || readByIndex

	prover.loops = append(prover.loops, current)
	prover.inferInvariant(current)
	prover.judgeLoop(current, specification)
	prover.running = prover.running[:depth]
	prover.unroll(current, specification)
	prover.leaveLoop(current, specification, exit)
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
	loops, obligations := len(prover.loops), len(prover.obligations)
	observe, text := len(prover.observe), len(prover.hypothesisText)
	reads, endings, ends := len(prover.reads), len(prover.endings), prover.roundEnds()
	dropJudged := prover.judgedInside()

	for exposed := len(prover.exposures); ; exposed = len(prover.exposures) {
		prover.state = before.copied()

		run()

		if !exposesOneOf(before, prover.exposures[exposed:]) || !prover.analyzer.canChange(code) {
			return
		}

		prover.path = path
		prover.loops, prover.obligations = prover.loops[:loops], prover.obligations[:obligations]
		prover.observe, prover.hypothesisText = prover.observe[:observe], prover.hypothesisText[:text]
		prover.reads, prover.endings = prover.reads[:reads], prover.endings[:endings]
		prover.dropRoundEnds(ends)
		dropJudged()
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

// loopExit is the state after a loop and the condition under which it is left.
type loopExit struct {
	values    []value
	condition smt.Term
}

// startLoop makes the carried bindings new constants and records where the
// loop starts.
func (prover *prover) startLoop(specification *loopSpecification) *loop {
	current := &loop{
		stateNames:       map[string]bool{},
		before:           nil,
		iterationLength:  specification.iterationLength,
		guardAfterBody:   specification.guardAfterBody,
		guard:            nil,
		guardText:        "",
		location:         prover.analyzer.location(prover.file, specification.node),
		kind:             specification.kind,
		unrollReason:     specification.unrollReason,
		slots:            nil,
		bindings:         nil,
		unknown:          nil,
		candidates:       nil,
		kept:             nil,
		dropped:          nil,
		entryPath:        prover.path,
		endPath:          nil,
		unrolled:         nil,
		node:             nil,
		inner:            nil,
		open:             nil,
		hypothesesBefore: len(prover.hypotheses),
		stateStart:       len(prover.declarations),
		stateEnd:         settings.EmptyLength,
		bodyEnd:          settings.EmptyLength,
		bodyHypotheses:   settings.EmptyLength,
		observeStart:     len(prover.observe),
		obligations:      span{start: settings.EmptyLength, end: settings.EmptyLength},
		reads:            span{start: len(prover.reads), end: len(prover.reads)},

		unrolledHypotheses: span{start: settings.EmptyLength, end: settings.EmptyLength},
	}

	prover.startLoopEpoch(specification)
	current.before = prover.state.copied()

	for _, symbol := range specification.carried {
		prover.carry(current, symbol, current.before.at(symbol))
	}

	current.stateEnd = len(prover.declarations)
	current.obligations.start = len(prover.obligations)

	return current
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
		symbol: symbol, name: name, value: len(current.slots), absent: len(current.slots) + singleArgument,
	})
	current.slots = append(current.slots,
		loopSlot{state: valueState, initial: initial.term, next: valueState, label: name},
		loopSlot{state: absentState, initial: absentTerm(initial), next: absentState, label: name + absentSuffix},
	)

	carried := scalarValue(valueState)
	prover.state.set(symbol, carried.withAbsent(absentState))
	prover.observe = append(
		prover.observe,
		smt.Observed{Label: name + " (at the start of an iteration)", Term: valueState},
	)
}

// runMainIteration runs the body once from the state constants and records
// the state at its end, and returns the state after the loop.
func (prover *prover) runMainIteration(current *loop, specification *loopSpecification) loopExit {
	guard, tested, stopped := prover.runIteration(specification)

	current.endPath = prover.path
	current.obligations.end = len(prover.obligations)
	current.bodyEnd = len(prover.declarations)
	current.bodyHypotheses = len(prover.hypotheses)
	current.reads.end = len(prover.reads)

	if specification.guard != nil && !specification.guardAfterBody {
		current.guard, current.guardText = &guard, nodeText(prover.file, specification.guard)
	}

	if stopped {
		current.endPath = []smt.Term{smt.BooleanLiteral(false)}
	}

	for _, binding := range current.bindings {
		next := prover.nextValue(current, binding)
		current.slots[binding.value].next, current.slots[binding.absent].next = next.term, absentTerm(next)
	}

	return prover.exitOf(current, specification, tested, guard, stopped)
}

// exitOf is the state after the loop: the state that the condition leaves when it
// is false, before the body, or for do...while after the body.
func (prover *prover) exitOf(
	current *loop,
	specification *loopSpecification,
	tested *sharedMap[*shimast.Symbol, value],
	guard smt.Term,
	stopped bool,
) loopExit {
	exit := loopExit{values: make([]value, len(current.bindings)), condition: smt.BooleanLiteral(true)}

	for index, binding := range current.bindings {
		exit.values[index] = tested.at(binding.symbol)
		if specification.guardAfterBody {
			exit.values[index] = prover.state.at(binding.symbol)
		}
	}

	switch {
	case specification.guardAfterBody && stopped:
		exit.condition = smt.BooleanLiteral(false)
	case specification.guard != nil:
		exit.condition = smt.Not(guard)
	default:
	}

	return exit
}

// nextValue is the value of a carried binding at the end of the body, as a
// number, string or boolean of its sort.
func (prover *prover) nextValue(current *loop, binding loopBinding) value {
	next := prover.state.at(binding.symbol)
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

// runIteration evaluates the condition before the body (for, while), runs
// the iteration and evaluates the condition after the body (do...while). It
// returns the condition, the state right after it when it stands before the body, which
// while (count-- > 0) has changed, and whether every path through the body stopped.
// A constant of the body has another value in each iteration, so what one of them shows about an
// error (errorNames) is not known in the next.
func (prover *prover) runIteration(
	specification *loopSpecification,
) (smt.Term, *sharedMap[*shimast.Symbol, value], bool) {
	errorNames := maps.Clone(prover.errorNames)
	defer func() { prover.errorNames = errorNames }()

	guard := smt.BooleanLiteral(true)
	if specification.guard != nil && !specification.guardAfterBody {
		guard = prover.condition(specification.guard)
		prover.path = appendTerm(prover.path, guard)
	}

	tested := prover.state.copied()

	if specification.iteration() {
		return guard, tested, true
	}

	if specification.guard != nil && specification.guardAfterBody {
		guard = prover.condition(specification.guard)
		prover.path = appendTerm(prover.path, guard)
	}

	return guard, tested, false
}

// leaveLoop sets the state after the loop.
func (prover *prover) leaveLoop(current *loop, specification *loopSpecification, exit loopExit) {
	prover.state = current.before
	for index, binding := range current.bindings {
		prover.state.set(binding.symbol, exit.values[index])
	}

	for _, symbol := range current.unknown {
		prover.state.set(symbol, unknownValue())
	}

	prover.path = appendTerm(current.entryPath, exit.condition)
	prover.startLoopEpoch(specification)
}

// unroll executes up to settings.MaximumUnrolledIterations iterations from the state
// before the loop, for bounded unrolling. Their obligations are dropped:
// the main iteration records them. Their hypotheses stay, because they only
// describe new constants, but a question is asked without them first (decide).
func (prover *prover) unroll(current *loop, specification *loopSpecification) {
	if current.unrollReason != "" {
		return
	}

	obligations, observe, path, text := len(
		prover.obligations,
	), len(
		prover.observe,
	), prover.path, len(
		prover.hypothesisText,
	)
	prover.state, prover.path = current.before.copied(), current.entryPath
	current.unrolledHypotheses.start = len(prover.hypotheses)

	for iteration := range settings.MaximumUnrolledIterations {
		prover.startLoopEpoch(specification)
		observed := len(prover.observe)

		prover.unrolledPosition = iteration
		_, _, stopped := prover.runIteration(specification)
		prover.unrolledPosition = notUnrolling

		if stopped {
			break
		}

		state := make([]smt.Term, settings.EmptyLength, len(current.slots))
		for _, binding := range current.bindings {
			next := prover.nextValue(current, binding)
			state = append(state, next.term, absentTerm(next))
		}

		current.unrolled = append(current.unrolled, unrolledIteration{
			path: prover.path, state: state, observe: iterationObservations(prover.observe[observed:], iteration),
		})
	}

	current.unrolledHypotheses.end = len(prover.hypotheses)
	prover.obligations, prover.observe = prover.obligations[:obligations], prover.observe[:observe]
	prover.path, prover.hypothesisText = path, prover.hypothesisText[:text]
	prover.startLoopEpoch(specification)
}

// iterationObservations labels the values an unrolled iteration observed
// with the iteration.
func iterationObservations(observed []smt.Observed, iteration int) []smt.Observed {
	labelled := make([]smt.Observed, settings.EmptyLength, len(observed))
	for _, current := range observed {
		labelled = append(labelled, smt.Observed{Label: current.Label + inIteration(iteration), Term: current.Term})
	}

	return labelled
}

// inIteration names an iteration, counted from 1, in labels.
func inIteration(iteration int) string {
	return " in iteration " + strconv.Itoa(iteration+singleArgument)
}
