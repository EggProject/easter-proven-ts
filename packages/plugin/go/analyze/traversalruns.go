package analyze

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// execution runs code of the project step by step, as JavaScript does. A value
// that is not known stays unknown, and the run stops where a branch or a call
// depends on it. So what a run shows holds for every input: the code came to its
// end, or it came back to a state that it had before, and then the same steps
// follow without an end.
type execution struct {
	analyzer    *Analyzer
	statements  map[shimast.Kind]func(statement *shimast.Node) completion
	expressions map[shimast.Kind]func(expression *shimast.Node) (executedValue, bool)
	// started is the code that the run began with.
	started *shimast.Node
	// endless is the state that came back.
	endless *endlessState
	// scope is the innermost scope, outer holds the variables from outside of the
	// code, and active are the scopes of everything that has not ended.
	scope *executionScope
	outer *executionScope
	// reader gets the elements of the generator that runs.
	reader *elementReader
	// awaited is the expression whose promise an await waits for.
	awaited *shimast.Node
	// forever keeps which called expressions are runForever.
	forever map[*shimast.Node]bool
	active  []*executionScope
	// traversals are the places whose traversal has not ended.
	traversals []*shimast.Node
	// positions are what the traversals have counted, and iterators the ones that
	// are written by hand.
	positions []func() int
	iterators []executedValue
	// pending is why the last expression has no value.
	pending completion
	caller  callerWay
	// guarded counts the open places that an error would lead to other code.
	guarded int
	steps   int
	depth   int
}

// callerWay says whether the code that calls a function waits for the promise that the
// function returns.
type callerWay int

const (
	callerGoesOn callerWay = iota
	callerWaits
)

// singleStep is what a statement, an expression or an element counts.
const singleStep = 1

// endlessState is a state that a run came back to.
type endlessState struct {
	loop       *shimast.Node
	values     string
	traversals []*shimast.Node
	rounds     int
}

// completionKind is the way in which a statement ends.
type completionKind int

const (
	endsNormally completionKind = iota
	endsWithBreak
	endsWithContinue
	endsWithReturn
	endsWithThrow
	// endsUndecided is the end of the run: a value that is not known decides what
	// comes next, or a state came back.
	endsUndecided
)

type completion struct {
	// target is the statement that a break leaves or the loop that a continue
	// repeats.
	target *shimast.Node
	value  executedValue
	kind   completionKind
}

func normalCompletion() completion {
	return completion{target: nil, value: undefinedValue(), kind: endsNormally}
}

func undecided() completion {
	return completion{target: nil, value: unknownExecuted(), kind: endsUndecided}
}

// executionScope holds the variables of a block or a function.
type executionScope struct {
	parent    *executionScope
	variables []*executedVariable
}

type executedVariable struct {
	symbol  *shimast.Symbol
	content executedValue
}

func (analyzer *Analyzer) newExecution(started *shimast.Node) *execution {
	outer := &executionScope{parent: nil, variables: nil}
	run := &execution{
		analyzer:    analyzer,
		statements:  nil,
		expressions: nil,
		started:     started,
		pending:     normalCompletion(),
		endless:     nil,
		scope:       outer,
		outer:       outer,
		active:      []*executionScope{outer},
		reader:      nil,
		traversals:  nil,
		positions:   nil,
		iterators:   nil,
		awaited:     nil,
		caller:      callerWaits,
		guarded:     settings.Zero,
		forever:     map[*shimast.Node]bool{},
		steps:       settings.Zero,
		depth:       settings.Zero,
	}
	run.statements = run.statementExecutors()
	run.expressions = run.expressionEvaluators()

	return run
}

// executionResult is what a run shows about the code that it ran.
type executionResult struct {
	endless *endlessState
	ends    bool
}

func (run *execution) result(last completion) executionResult {
	return executionResult{endless: run.endless, ends: last.kind != endsUndecided && run.endless == nil}
}

// executed is what a run of a whole function, or of a module, shows. It starts
// where the code starts, with parameters that are not known, so a state that it
// reaches is reached by every call.
func (analyzer *Analyzer) executed(code *shimast.Node) executionResult {
	if known, found := analyzer.executions[code]; found {
		return known
	}

	result := executionResult{endless: nil, ends: false}

	switch {
	case analyzer.searchListReplacements().changed != "":
		// Nothing says what the elements of an array are.
	case code.Kind == shimast.KindSourceFile:
		run := analyzer.newExecution(code)
		leave := run.enter(run.outer)
		result = run.result(run.executeAll(code.Statements()))

		leave()
	case shimast.IsFunctionLike(code) && code.Body() != nil && !makesGenerator(code):
		run := analyzer.newExecution(code)
		leave := run.enter(run.outer)

		for _, parameter := range code.Parameters() {
			run.declareUnknown(parameter.Name())
		}

		result = run.result(run.executeBody(code))

		leave()
	default:
	}

	analyzer.executions[code] = result

	return result
}

// endsAlone reports whether a run of a traversal alone comes to its end, where
// nothing is known about what ran before. A state that comes back there is no
// proof of the opposite, because the program may never reach it.
func (analyzer *Analyzer) endsAlone(found *traversal) bool {
	if analyzer.searchListReplacements().changed != "" {
		return false
	}

	run := analyzer.newExecution(found.whole)
	leave := run.enter(run.outer)

	defer leave()

	if found.whole.Kind == shimast.KindForOfStatement {
		return run.result(run.execute(found.whole)).ends
	}

	if len(found.code) == settings.EmptyLength && !found.waits {
		return run.result(run.readAll(found)).ends
	}

	if _, known := run.evaluate(found.whole); !known {
		return run.result(run.pending).ends
	}

	return run.endless == nil
}

// readAll takes every element of a traversal without code of its own.
func (run *execution) readAll(found *traversal) completion {
	iterable, known := run.evaluate(found.iterable)
	if !known {
		return run.pending
	}

	return run.each(found.node, iterable, func(executedValue) completion { return normalCompletion() })
}

// endlessStateAt is the state in which the repetition at a node never ends, or "".
// The code around it reaches the state from its start.
func (analyzer *Analyzer) endlessStateAt(node *shimast.Node) string {
	endless := analyzer.executed(codeAround(node)).endless
	if endless == nil || !slices.Contains(endless.traversals, node) {
		return ""
	}

	return analyzer.stateText(endless)
}

// codeAround is the function around a node, or its module.
func codeAround(node *shimast.Node) *shimast.Node {
	if code := enclosingFunction(node); code != nil {
		return code
	}

	return sourceFileOf(node).AsNode()
}

// stateText writes a state for a message: the values of the variables at the start
// of a round, and how many rounds later they are the same again.
func (analyzer *Analyzer) stateText(found *endlessState) string {
	const singleRound = 1

	place := " at " + analyzer.location(sourceFileOf(found.loop), found.loop)

	rounds := "a further round"
	if found.rounds != singleRound {
		rounds = strconv.Itoa(found.rounds) + " further rounds"
	}

	if found.values == "" {
		return "a round" + place + ", and nothing has changed after " + rounds
	}

	return found.values + place + ", and the same again after " + rounds
}

// countStep reports whether the run may take further steps.
func (run *execution) countStep(steps int) bool {
	run.steps += steps

	return run.steps <= settings.ExecutionStepLimit && run.endless == nil
}

// stop ends the run at an expression whose value it cannot know.
func (run *execution) stop() (executedValue, bool) {
	run.pending = undecided()

	return unknownExecuted(), false
}

// enter opens a scope and returns what closes it again.
func (run *execution) enter(parent *executionScope) func() {
	scope, active := run.scope, len(run.active)
	run.scope = &executionScope{parent: parent, variables: nil}
	run.active = append(run.active, run.scope)

	return func() { run.scope, run.active = scope, run.active[:active] }
}

func (run *execution) declare(symbol *shimast.Symbol, content executedValue) {
	for _, variable := range run.scope.variables {
		if variable.symbol == symbol {
			variable.content = content

			return
		}
	}

	run.scope.variables = append(run.scope.variables, &executedVariable{symbol: symbol, content: content})
}

// declareUnknown declares every name of a parameter without its value.
func (run *execution) declareUnknown(name *shimast.Node) {
	if name.Kind == shimast.KindIdentifier {
		run.declare(run.analyzer.checker.GetSymbolAtLocation(name), unknownExecuted())

		return
	}

	for _, element := range name.AsBindingPattern().Elements.Nodes {
		if element.Kind == shimast.KindBindingElement && element.Name() != nil {
			run.declareUnknown(element.Name())
		}
	}
}

// variable is the variable of a symbol. One that is declared outside of the code
// that runs is made when it is first read; for one of the code itself that has no
// value yet it is nil.
func (run *execution) variable(symbol *shimast.Symbol) *executedVariable {
	if symbol == nil {
		return nil
	}

	if variable := run.scope.variable(symbol); variable != nil {
		return variable
	}

	declaration := symbol.ValueDeclaration()
	if declaration == nil || !run.isOutside(declaration) {
		return nil
	}

	variable := &executedVariable{symbol: symbol, content: unknownExecuted()}
	run.outer.variables = append(run.outer.variables, variable)

	if run.analyzer.isProjectFile(sourceFileOf(declaration)) {
		variable.content = run.outerValue(symbol, declaration)
	}

	return variable
}

// variable is the variable of a symbol in a scope or in one around it, or nil.
func (scope *executionScope) variable(symbol *shimast.Symbol) *executedVariable {
	for ; scope != nil; scope = scope.parent {
		for _, variable := range scope.variables {
			if variable.symbol == symbol {
				return variable
			}
		}
	}

	return nil
}

// isOutside reports whether a declaration stands outside of the code that the run
// began with, in a function around it or in a module. Every other variable is
// declared by the run itself, and before that JavaScript throws.
func (run *execution) isOutside(declaration *shimast.Node) bool {
	home := enclosingFunction(declaration)

	return !inside(declaration, run.started) && (home == nil || inside(run.started, home))
}

// outerValue is the value of a variable outside of the code that runs, where no
// code can have changed it: a function, a written constant, or a constant whose
// object is only read.
func (run *execution) outerValue(symbol *shimast.Symbol, declaration *shimast.Node) executedValue {
	if declaration.Kind == shimast.KindFunctionDeclaration && declaration.Body() != nil &&
		len(symbol.Declarations()) == singleDeclaration {
		return functionValue(declaration, run.outer)
	}

	if !isConstant(symbol) || declaration.Initializer() == nil {
		return unknownExecuted()
	}

	made := skipOuter(declaration.Initializer())
	if !run.analyzer.keepsFirstContent(symbol, made) {
		return unknownExecuted()
	}

	scope, pending := run.scope, run.pending
	run.scope = run.outer
	content, known := run.evaluate(made)
	run.scope, run.pending = scope, pending

	if !known || !content.isFlat() {
		return unknownExecuted()
	}

	return content
}

// keepsFirstContent reports whether a constant always has what its initializer makes: a
// function, a written value, or an object that is only read.
func (analyzer *Analyzer) keepsFirstContent(constant *shimast.Symbol, made *shimast.Node) bool {
	if isFunctionExpression(made) || isPrimitiveLiteral(made) {
		return true
	}

	return (made.Kind == shimast.KindObjectLiteralExpression || analyzer.makesCollection(made)) &&
		analyzer.neverChanges(constant)
}

// forgetOuter forgets what other code can have changed during an await. It
// reports whether nothing that the run made is within its reach.
func (run *execution) forgetOuter() bool {
	for _, variable := range run.outer.variables {
		if isConstant(variable.symbol) || variable.content.isFunction() {
			continue
		}

		if variable.content.kind == objectKind {
			return false
		}

		variable.content = unknownExecuted()
	}

	return true
}

// repetition compares the states at the start of the rounds of a loop. The saved
// state is replaced after 1, 2, 4, 8 and further rounds, so that a cycle of every
// length is found with one state in memory (the algorithm of Brent).
type repetition struct {
	loop   *shimast.Node
	saved  string
	rounds int
	limit  int
}

func newRepetition(loop *shimast.Node) *repetition {
	return &repetition{loop: loop, saved: "", rounds: settings.Zero, limit: settings.Zero}
}

// goesOn reports whether the run may take a further round of a loop: the state at
// its start is a new one, and the limit of steps is not reached.
func (run *execution) goesOn(current *repetition) bool {
	const (
		bytesOfStep = 16
		firstLimit  = 1
		doubled     = 2
	)

	state := newStateText(run)
	text := state.text()

	if !run.countStep(singleStep + len(text)/bytesOfStep) {
		return false
	}

	if current.limit > settings.Zero && text == current.saved {
		run.endless = &endlessState{
			loop: current.loop, values: state.readable(), rounds: current.rounds,
			traversals: slices.Clone(run.traversals),
		}

		return false
	}

	if current.rounds == current.limit {
		current.saved, current.rounds, current.limit = text, settings.Zero, max(firstLimit, current.limit*doubled)
	}

	current.rounds++

	return true
}

// stateText writes down everything that decides what the code of a loop does: the
// variables of every scope that has not ended, with the objects behind them, what
// the traversals have counted, and which readers have left their generator.
type stateText struct {
	run     *execution
	objects map[*executedObject]int
	scopes  map[*executionScope]int
	builder strings.Builder
}

func newStateText(run *execution) *stateText {
	return &stateText{
		run: run, builder: strings.Builder{}, objects: map[*executedObject]int{}, scopes: map[*executionScope]int{},
	}
}

func (state *stateText) text() string {
	for _, scope := range state.run.active {
		state.scope(scope)
	}

	for _, position := range state.run.positions {
		fmt.Fprintf(&state.builder, "@%d", position())
	}

	for _, iterator := range state.run.iterators {
		state.value(iterator)
	}

	for reader := state.run.reader; reader != nil; reader = reader.outer {
		fmt.Fprintf(&state.builder, "|%t", reader.closes)
	}

	return state.builder.String()
}

func (state *stateText) scope(scope *executionScope) {
	if scope == nil {
		return
	}

	if number, found := state.scopes[scope]; found {
		fmt.Fprintf(&state.builder, "{%d}", number)

		return
	}

	state.scopes[scope] = len(state.scopes)

	state.builder.WriteString("{")

	for _, variable := range scope.variables {
		state.builder.WriteString(variable.symbol.Name() + "=")
		state.value(variable.content)
	}

	state.scope(scope.parent)
	state.builder.WriteString("}")
}

func (state *stateText) value(current executedValue) {
	if current.kind != objectKind {
		state.builder.WriteString(current.describe() + ";")

		return
	}

	object := current.object
	if number, found := state.objects[object]; found {
		fmt.Fprintf(&state.builder, "#%d;", number)

		return
	}

	state.objects[object] = len(state.objects)
	fmt.Fprintf(&state.builder, "%d%s%d%t(", object.kind, object.view, object.position, object.finished)

	if function := object.function; function != nil {
		fmt.Fprintf(&state.builder, "%s:%d", sourceFileOf(function).FileName(), function.Pos())
		state.scope(object.scope)
	}

	for _, name := range object.names {
		state.builder.WriteString(strconv.Quote(name) + ":")
		state.value(object.fields[name])
	}

	for _, element := range object.elements {
		state.value(element)
	}

	for _, entry := range object.live() {
		state.value(entry.key)
		state.value(entry.content)
	}

	if object.viewed != nil {
		state.value(*object.viewed)
	}

	state.builder.WriteString(")")
}

// readable are the variables of the state for a message, with the values that
// can be written down.
func (state *stateText) readable() string {
	var parts []string

	for _, scope := range state.run.active {
		for _, variable := range scope.variables {
			if variable.content.kind != unknownKind && !variable.content.isFunction() &&
				!variable.content.is(plainForm) {
				parts = append(parts, variable.symbol.Name()+" = "+variable.content.describe())
			}
		}
	}

	return strings.Join(parts, ", ")
}
