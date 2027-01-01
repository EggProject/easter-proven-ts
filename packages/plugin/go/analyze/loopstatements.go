package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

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

// executeLoopStatement runs for, while, do...while, for...of and for...in statements as loops
// with inferred invariants, and reports whether no path goes on behind them.
func (prover *prover) executeLoopStatement(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindForStatement:
		return prover.executeFor(statement)
	case shimast.KindWhileStatement:
		loop := statement.AsWhileStatement()

		return prover.runLoop(prover.statementLoop(statement, "while loop", loop.Expression, loop.Statement))
	case shimast.KindDoStatement:
		loop := statement.AsDoStatement()
		specification := prover.statementLoop(statement, "do...while loop", loop.Expression, loop.Statement)
		specification.guardAfterBody = true

		return prover.runLoop(specification)
	case shimast.KindForInStatement:
		return prover.executeForIn(statement)
	default:
		return prover.executeForOf(statement)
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
		iteration: func() bool { return prover.executeStatement(body) }, advance: nil, body: body,
		iterated: nil, length: nil, lengthBefore: nil, element: nil, node: statement,
		guard: guard, kind: kind, unrollReason: "",
		carried: prover.carriedBy(statement), guardAfterBody: false, isEndless: false,
		changes: false, entered: noEpoch, run: unseenRun(),
	}
}

// executeFor runs for (initializer; condition; incrementor) body.
func (prover *prover) executeFor(statement *shimast.Node) bool {
	loop := statement.AsForStatement()

	switch {
	case loop.Initializer == nil:
	case loop.Initializer.Kind == shimast.KindVariableDeclarationList:
		prover.declare(loop.Initializer)
	default:
		prover.value(loop.Initializer)
	}

	specification := prover.statementLoop(statement, "for loop", loop.Condition, loop.Statement)
	specification.isEndless = loop.Condition == nil

	if loop.Incrementor != nil {
		specification.advance = func() { prover.value(loop.Incrementor) }
	}

	return prover.runLoop(specification)
}

// executeForOf runs for (const element of iterable) body: each iteration
// binds an arbitrary element of the iterable.
func (prover *prover) executeForOf(statement *shimast.Node) bool {
	loop := statement.AsForInOrOfStatement()

	iterable := prover.value(loop.Expression)
	prover.implicitRun(statement)

	if loop.AwaitModifier != nil || prover.analyzer.methodOverridden(iteratorSymbol) {
		// The elements are promises, whose values the loop gets, or the iterator can give
		// other values than the elements.
		iterable = unknownValue()
	}

	return prover.runIterations(statement, "for...of loop", iterable, "element of ")
}

// executeForIn runs for (const name in object) body: each iteration binds the name of a
// member, which is any text.
func (prover *prover) executeForIn(statement *shimast.Node) bool {
	prover.value(statement.AsForInOrOfStatement().Expression)

	return prover.runIterations(statement, "for...in loop", unknownValue(), "name of a member of ")
}

// runIterations runs the loop of a for...of or a for...in statement over a value.
func (prover *prover) runIterations(statement *shimast.Node, kind string, iterable value, what string) bool {
	loop := statement.AsForInOrOfStatement()
	specification := prover.statementLoop(statement, kind, nil, loop.Statement)
	prover.iterate(specification, iterable)
	specification.iteration = func() bool {
		specification.element = prover.bindIteration(
			loop.Initializer, iterable, what+nodeText(prover.file, loop.Expression),
		)
		prover.believeLoopKey(statement)

		first := len(prover.leaving)
		stopped := prover.executeStatement(loop.Statement)

		if loop.Initializer.Kind == shimast.KindVariableDeclarationList {
			prover.disposeBehind(first, nil, func() { prover.disposeList(loop.Initializer) })
		}

		// A path that leaves the loop before its last element closes the iterator.
		ended, path := prover.here(), prover.path
		prover.disposeBehind(first, loop.Statement, func() { prover.implicitRun(statement) })
		prover.continueFrom(ended)
		prover.path = path

		return stopped
	}

	return prover.runLoop(specification)
}

// bindIteration gives the target of a for...of loop its next element, and returns it.
func (prover *prover) bindIteration(target *shimast.Node, iterable value, label string) *value {
	name := loopVariable(target)
	if name == nil {
		return prover.bindLoopTarget(target, iterable, label)
	}

	element, facts := prover.iterationElement(iterable, name, label)
	prover.path = append(appendTerm(prover.path), facts...)
	prover.observeValue(label, element)

	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, element)
	}

	return &element
}

// bindLoopTarget handles what a for...of loop gives its values to when it is no
// single new variable: for (order.price of prices), for (const { name } of people).
func (prover *prover) bindLoopTarget(target *shimast.Node, iterable value, label string) *value {
	isNew := target.Kind == shimast.KindVariableDeclarationList
	if isNew {
		// The head of the loop declares one pattern.
		target = target.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name()
	}

	element, facts := prover.iterationElement(iterable, target, label)
	prover.path = append(appendTerm(prover.path), facts...)

	if isNew {
		prover.patternRun(target)
		prover.bindPattern(target, element)
		prover.patternRun(target)
	} else {
		prover.assign(target, element)
	}

	return &element
}

// iterate sets the array a loop iterates, and its length when no iteration changes it. Only
// for...of looks at each position for an element that is there then. The methods of an array
// take its length before, and skip an element that is gone.
func (prover *prover) iterate(specification *loopSpecification, iterable value) {
	if iterable.array == nil || iterable.mayBeAbsent() {
		// There can be any number of elements.
		return
	}

	specification.iterated = iterable.array

	length := prover.snapshotOf(iterable.array).length

	switch {
	case !iterable.array.mutable || !prover.analyzer.canChange(specification.node):
		specification.length = &length
	case specification.node.Kind != shimast.KindForOfStatement:
		specification.lengthBefore = &length
	default:
	}
}

// notUnrolling is unrolledPosition outside an iteration that is written out.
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

	element := prover.indexRead(iterable.array, prover.unrolledPosition, node)
	if element.mayBeAbsent() && element.absent.Text == smt.Not(inBounds).Text {
		// The iteration runs only when the array has the position.
		element.absent = nil
	}

	return element, []smt.Term{inBounds}
}

// forEachMethod is the array method whose callback the prover runs as the
// body of a loop.
const forEachMethod = "forEach"

// isInlinedForEach reports whether a call is values.forEach(callback) of the
// standard library whose callback the prover runs as the body of a loop: a
// function or arrow expression, not async and not a generator, with at most
// one parameter, a name or a pattern that takes fields of an object, and without a
// return statement.
func (analyzer *Analyzer) isInlinedForEach(call *shimast.Node) bool {
	if !isMethodCall(call, forEachMethod) || len(call.Arguments()) != singleArgument {
		return false
	}

	callback := skipOuter(call.Arguments()[settings.FirstElement])

	return isInlinableCallback(callback) && analyzer.takesPlainFields(call, callback) &&
		analyzer.callsStandardLibrary(call)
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
// a function or arrow expression of at most one parameter, neither async nor a
// generator, without a return statement.
func isInlinableCallback(callback *shimast.Node) bool {
	return isCallback(callback) && !hasReturn(callback.Body()) && isPlainFunction(callback)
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
	parent := function.Parent
	for parent != nil && parent.Kind == shimast.KindParenthesizedExpression {
		parent = parent.Parent
	}

	return parent != nil && parent.Kind == shimast.KindCallExpression && len(parent.Arguments()) == singleArgument &&
		skipOuter(parent.Arguments()[settings.FirstElement]) == function && analyzer.isInlinedForEach(parent)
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
	prover.exposeForEachElements(callback, receiver)

	specification := &loopSpecification{
		iteration: nil, advance: nil, body: nil, iterated: nil, length: nil, lengthBefore: nil, element: nil,
		node: node, guard: nil, kind: "forEach loop", unrollReason: "",
		carried: prover.carriedBy(callback), guardAfterBody: false, isEndless: false,
		changes: false, entered: noEpoch, run: unseenRun(),
	}
	prover.iterate(specification, receiver)
	specification.iteration = func() bool {
		if parameters := callback.Parameters(); len(parameters) == singleParameter {
			specification.element = prover.bindElementParameter(
				parameters[settings.FirstElement], receiver, label, forEachMethod,
			)
		}

		return prover.forEachIteration(callback)
	}
	prover.runLoop(specification)

	return absentValue()
}

// forEachIteration runs the body of a forEach callback, whose parameter has its element.
func (prover *prover) forEachIteration(callback *shimast.Node) bool {
	prover.believeCallbackKey(callback)

	body := callback.Body()
	if body.Kind == shimast.KindBlock {
		return prover.executeBlock(body)
	}

	prover.value(body)

	return false
}
