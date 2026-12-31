package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The reasons bounded unrolling is not used for a loop.
const (
	iteratesUnknown = "the loop iterates a value the prover does not analyse"
	iteratesMutable = "the loop iterates an array that can change while it runs"
	readsByIndex    = "the loop reads elements by index, which unrolling would read independently"
)

// jumpReason describes the bindings of a loop the prover does not analyse
// because of break, continue or a label.
const jumpReason = "assigned in a loop with break, continue or a label, which the prover does not analyse"

// carriedBy are the bindings assigned in node that exist before it, in
// declaration order: the state a loop carries from one iteration to the next.
func (prover *prover) carriedBy(node *shimast.Node) []*shimast.Symbol {
	assigned := prover.analyzer.assignedNames(node)

	var carried []*shimast.Symbol

	for _, symbol := range inDeclarationOrder(prover.state.entries()) {
		if assigned[symbol.Name()] {
			carried = append(carried, symbol)
		}
	}

	return carried
}

// hasJump reports whether node contains break, continue or a labelled
// statement outside nested functions.
func hasJump(node *shimast.Node) bool {
	found := false

	var visit func(current *shimast.Node) bool

	visit = func(current *shimast.Node) bool {
		switch {
		case current.Kind == shimast.KindBreakStatement || current.Kind == shimast.KindContinueStatement ||
			current.Kind == shimast.KindLabeledStatement:
			found = true
		case !shimast.IsFunctionLike(current):
			current.ForEachChild(visit)
		default:
		}

		return found
	}
	node.ForEachChild(visit)

	return found
}

// executeLoopStatement runs for, while, do...while and for...of statements
// as loops with inferred invariants. A loop with break, continue or a label
// is not analysed: what it assigns is unknown.
func (prover *prover) executeLoopStatement(statement *shimast.Node) bool {
	if hasJump(statement) || isForAwait(statement) {
		prover.judgeApart(statement)
		prover.withoutJudging(func() { prover.executeUnknownBecause(statement, jumpReason) })

		return false
	}

	prover.runLoopStatement(statement)

	return false
}

// runLoopStatement runs a for, while, do...while or for...of statement as a loop.
func (prover *prover) runLoopStatement(statement *shimast.Node) {
	switch statement.Kind {
	case shimast.KindForStatement:
		prover.executeFor(statement)
	case shimast.KindWhileStatement:
		loop := statement.AsWhileStatement()
		prover.runLoop(prover.statementLoop(statement, "while loop", loop.Expression, loop.Statement))
	case shimast.KindDoStatement:
		loop := statement.AsDoStatement()
		specification := prover.statementLoop(statement, "do...while loop", loop.Expression, loop.Statement)
		specification.guardAfterBody = true
		prover.runLoop(specification)
	default:
		prover.executeForOf(statement)
	}
}

// isAwaitUsing reports whether a node is the list of an await using declaration,
// which waits at the end of its block.
func isAwaitUsing(node *shimast.Node) bool {
	return node.Kind == shimast.KindVariableDeclarationList &&
		node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
}

// isForAwait reports whether a statement is for await...of.
func isForAwait(statement *shimast.Node) bool {
	return statement.Kind == shimast.KindForOfStatement && statement.AsForInOrOfStatement().AwaitModifier != nil
}

// statementLoop specifies a loop that runs body while guard holds.
func (prover *prover) statementLoop(
	statement *shimast.Node,
	kind string,
	guard, body *shimast.Node,
) *loopSpecification {
	return &loopSpecification{
		iteration:       func() bool { return prover.runRound(statement, body) },
		iterationLength: nil, node: statement, guard: guard, kind: kind, unrollReason: "",
		carried: prover.carriedBy(statement), guardAfterBody: false, changes: false, entered: noEpoch, run: unseenRun(),
	}
}

// executeFor runs for (initializer; condition; incrementor) body.
func (prover *prover) executeFor(statement *shimast.Node) {
	loop := statement.AsForStatement()

	switch {
	case loop.Initializer == nil:
	case loop.Initializer.Kind == shimast.KindVariableDeclarationList:
		prover.declare(loop.Initializer)
		prover.recordPatterns(loop.Initializer)
	default:
		prover.value(loop.Initializer)
	}

	specification := prover.statementLoop(statement, "for loop", loop.Condition, loop.Statement)
	specification.iteration = func() bool {
		if prover.runRound(statement, loop.Statement) {
			return true
		}

		if loop.Incrementor != nil {
			prover.value(loop.Incrementor)
		}

		return false
	}
	prover.runLoop(specification)
}

// executeForOf runs for (const element of iterable) body: each iteration
// binds an arbitrary element of the iterable.
func (prover *prover) executeForOf(statement *shimast.Node) {
	loop := statement.AsForInOrOfStatement()

	iterable := prover.value(loop.Expression)
	prover.implicitRun(statement)
	prover.iterated[statement] = iterable

	if isForAwait(statement) || prover.analyzer.methodOverridden(iteratorSymbol) {
		// Its iterator can give other values than its elements.
		iterable = unknownValue()
	}

	label := "element of " + nodeText(prover.file, loop.Expression)

	specification := prover.statementLoop(statement, "for...of loop", nil, loop.Statement)
	prover.iterate(specification, iterable)
	specification.iteration = func() bool {
		prover.bindIteration(loop.Initializer, iterable, label)
		stopped := prover.runRound(statement, loop.Statement)

		if loop.Initializer.Kind == shimast.KindVariableDeclarationList {
			prover.disposeList(loop.Initializer)
		}

		return stopped
	}
	prover.runLoop(specification)
}

// bindIteration gives the target of a for...of loop its next element.
func (prover *prover) bindIteration(target *shimast.Node, iterable value, label string) {
	defer prover.recordTargets(target)

	name := loopVariable(target)
	if name == nil {
		prover.bindLoopTarget(target, iterable, label)

		return
	}

	element, facts := prover.iterationElement(iterable, name, label)
	prover.path = append(appendTerm(prover.path), facts...)
	prover.observeValue(label, element)

	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, element)
	}
}

// bindLoopTarget handles what a for...of loop gives its values to when it is no
// single new variable: for (order.price of prices), for (const [name] of names).
func (prover *prover) bindLoopTarget(target *shimast.Node, iterable value, label string) {
	if target.Kind == shimast.KindVariableDeclarationList {
		prover.bindUnknownPattern(target)

		return
	}

	element, facts := prover.iterationElement(iterable, target, label)
	prover.path = append(appendTerm(prover.path), facts...)
	prover.assign(target, element)
}

// iterate sets the length of the array a loop iterates and, when bounded
// unrolling is not used for it, the reason: unrolling reads the element of
// each iteration at its position, which is a real run only for an array that
// does not change while the loop runs.
func (prover *prover) iterate(specification *loopSpecification, iterable value) {
	switch {
	case iterable.array == nil || iterable.mayBeAbsent():
		specification.unrollReason = iteratesUnknown
	case iterable.array.mutable:
		specification.unrollReason = iteratesMutable
	default:
		length := prover.snapshotOf(iterable.array).length
		specification.iterationLength = &length
	}
}

// notUnrolling is unrolledPosition outside bounded unrolling.
const notUnrolling = -1

// iterationElement is the element of an iteration: an arbitrary element of
// the iterated array, or in an unrolled iteration the element at the
// position of the iteration, so that the unrolled iterations are a real run
// over the array in order.
func (prover *prover) iterationElement(iterable value, node *shimast.Node, label string) (value, []smt.Term) {
	if prover.unrolledPosition == notUnrolling || iterable.array == nil || iterable.mayBeAbsent() {
		return prover.iteratedElement(iterable, node, label)
	}

	position := float64(prover.unrolledPosition)
	inBounds := smt.Compare(settings.LessThan, smt.Number(position), prover.snapshotOf(iterable.array).length)

	return prover.indexRead(iterable.array, prover.unrolledPosition, node), []smt.Term{inBounds}
}

// forEachMethod is the array method whose callback the prover runs as the
// body of a loop.
const forEachMethod = "forEach"

// isInlinedForEach reports whether a call is values.forEach(callback) of the
// standard library whose callback the prover runs as the body of a loop: a
// function or arrow expression, not async and not a generator, with at most
// one parameter named by an identifier, and without a return statement.
func (analyzer *Analyzer) isInlinedForEach(call *shimast.Node) bool {
	return isMethodCall(call, forEachMethod) && len(call.Arguments()) == singleArgument &&
		isInlinableCallback(skipOuter(call.Arguments()[settings.FirstElement])) && analyzer.callsStandardLibrary(call)
}

// isMethodCall reports whether a call is value.method(...) without optional
// chaining.
func isMethodCall(call *shimast.Node, method string) bool {
	if call.Kind != shimast.KindCallExpression || call.AsCallExpression().QuestionDotToken != nil {
		return false
	}

	callee := skipOuter(call.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression &&
		callee.AsPropertyAccessExpression().QuestionDotToken == nil &&
		callee.AsPropertyAccessExpression().Name().Text() == method
}

// isInlinableCallback reports whether a callback can be the body of a loop:
// a function or arrow expression of at most one parameter named by an
// identifier, neither async nor a generator, without a return statement.
func isInlinableCallback(callback *shimast.Node) bool {
	return isCallback(callback) && !hasReturn(callback.Body()) && hasIdentifierParameters(callback) &&
		isPlainFunction(callback)
}

// isPlainFunction reports whether a function is neither async nor a generator.
func isPlainFunction(function *shimast.Node) bool {
	return function.ModifierFlags()&shimast.ModifierFlagsAsync == noFlags &&
		(function.BodyData() == nil || function.BodyData().AsteriskToken == nil)
}

// isInlinedForEachCallback reports whether a function is the callback of an
// inlined forEach: its body is analysed as the body of a loop of the
// enclosing function, not as a function of its own.
func (analyzer *Analyzer) isInlinedForEachCallback(function *shimast.Node) bool {
	parent := withOuter(function).Parent

	return parent != nil && parent.Kind == shimast.KindCallExpression && len(parent.Arguments()) == singleArgument &&
		skipOuter(parent.Arguments()[settings.FirstElement]) == function && analyzer.isInlinedForEach(parent)
}

// hasIdentifierParameters reports whether every parameter of a function is
// named by an identifier.
func hasIdentifierParameters(function *shimast.Node) bool {
	for _, parameter := range function.Parameters() {
		if parameter.Name() == nil || parameter.Name().Kind != shimast.KindIdentifier {
			return false
		}
	}

	return true
}

// hasReturn reports whether a function body has a return statement outside
// nested functions.
func hasReturn(body *shimast.Node) bool {
	found := false

	var visit func(current *shimast.Node) bool

	visit = func(current *shimast.Node) bool {
		switch {
		case current.Kind == shimast.KindReturnStatement:
			found = true
		case !shimast.IsFunctionLike(current):
			current.ForEachChild(visit)
		default:
		}

		return found
	}
	body.ForEachChild(visit)

	return found
}

// forEachLoop runs values.forEach(callback) as a loop whose body is the
// callback with its parameter bound to an arbitrary element. forEach returns
// undefined.
func (prover *prover) forEachLoop(node, callee *shimast.Node, receiver value) value {
	callback := skipOuter(node.Arguments()[settings.FirstElement])
	label := "element of " + nodeText(prover.file, callee.Expression())

	specification := &loopSpecification{
		iteration:       func() bool { return prover.forEachIteration(callback, receiver, label) },
		iterationLength: nil, node: node, guard: nil, kind: "forEach loop", unrollReason: "",
		carried: prover.carriedBy(callback), guardAfterBody: false, changes: false, entered: noEpoch, run: unseenRun(),
	}
	prover.iterate(specification, receiver)
	prover.iterated[node] = receiver
	prover.runLoop(specification)

	return absentValue()
}

// forEachIteration binds the parameter of a forEach callback to an element,
// which must satisfy the declared type of the parameter, and runs the body.
func (prover *prover) forEachIteration(callback *shimast.Node, receiver value, label string) bool {
	if parameters := callback.Parameters(); len(parameters) == singleParameter {
		prover.bindElementParameter(parameters[settings.FirstElement], receiver, label, forEachMethod)
	}

	body := callback.Body()
	if body.Kind == shimast.KindBlock {
		return prover.executeBlock(body)
	}

	prover.value(body)

	return false
}

// bindElementParameter binds a callback parameter to an arbitrary element of
// the receiver. A parameter with a declared type gets the obligations of the
// type for the element; when the receiver is not a known array, the
// parameter is a value of its type, which the entry check of the callback
// checks.
func (prover *prover) bindElementParameter(parameter *shimast.Node, receiver value, label, method string) {
	name := parameter.Name()
	element, facts := prover.iterationElement(receiver, name, label)
	prover.path = append(appendTerm(prover.path), facts...)
	prover.observeValue(label, element)

	if parameter.Type() == nil {
		prover.standsIn(parameter.Initializer())
	} else {
		declared := prover.analyzer.shapeOf(parameter.Type())
		text := name.Text()
		prover.obligateDefault(parameter.Initializer(), declared, "parameter "+text)
		prover.obligateShape(declared, element, place{
			node:      parameter,
			target:    target(argumentPrefix+text, " of the "+method+" callback", passesPrefix+text, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   false,
		})

		if receiver.array == nil {
			element = prover.assumeFresh(declared, text, name)
			if receiver.source != nil {
				prover.exposeSourceTo(declared, receiver.source)
				element.source = receiver.source
			}
		}
	}

	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, element)
	}
}
