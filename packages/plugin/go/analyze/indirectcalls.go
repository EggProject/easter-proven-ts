package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// call, apply and bind of a function, Reflect.apply and Reflect.construct run a function that they get
// as a value (https://tc39.es/ecma262/#sec-function.prototype.call). TypeScript compares what they pass
// on without the conditions, so it is compared here with the parameters of that function.

// indirectCall is a call of a function through a function of the standard library.
type indirectCall struct {
	// node is the whole call, and function what it runs.
	node, function *shimast.Node
	// receiver is what this is in the function, or nil when it gets none.
	receiver *shimast.Node
	// list is the argument that holds all arguments that are passed on, or nil, and firstGiven is the
	// position of the first one when they stand one after the other.
	list       *shimast.Node
	firstGiven int
	// makes is set when the call makes an object of a class, and leaves when it makes a function that gets
	// the arguments which are left.
	makes, leaves bool
}

// indirectCallOf is the call that a call of a function of the standard library passes on, or nil.
func indirectCallOf(node, callee, declaration *shimast.Node) *indirectCall {
	if node.Kind != shimast.KindCallExpression || !isMemberAccess(callee) || !isStandardDeclaration(declaration) {
		return nil
	}

	function := standardFunctionOf(declaration)
	if slices.Contains(functionOwners(), function.owner) && callsItsObject(function.name) {
		return callOfObject(node, callee, function.name)
	}

	if function.owner == reflectNamespace &&
		(len(node.Arguments()) >= reflectArguments || slices.ContainsFunc(node.Arguments(), isSpread)) {
		return callOfReflect(node, function.name)
	}

	return nil
}

// callOfObject is a call of call, apply or bind.
func callOfObject(node, callee *shimast.Node, name string) *indirectCall {
	arguments := node.Arguments()
	passed := &indirectCall{
		node: node, function: callee.Expression(), receiver: writtenAt(arguments, settings.FirstElement),
		firstGiven: singleArgument, list: nil, makes: false, leaves: name == bindMethod,
	}

	switch {
	case isSpread(passed.receiver):
		// Nobody knows which element is this, so the first one can be an argument, too.
		passed.firstGiven = settings.FirstElement
	case name == applyMethod:
		passed.firstGiven, passed.list = len(arguments), writtenAt(arguments, singleArgument)
	default:
	}

	return passed
}

// callOfReflect is a call of Reflect.apply or Reflect.construct, or nil.
func callOfReflect(node *shimast.Node, name string) *indirectCall {
	arguments := node.Arguments()
	passed := &indirectCall{
		node: node, function: arguments[settings.FirstElement], receiver: nil, firstGiven: len(arguments),
		list: writtenAt(arguments, singleArgument), makes: true, leaves: false,
	}

	switch name {
	case constructMethod:
		return passed
	case applyMethod:
		passed.makes, passed.receiver = false, writtenAt(arguments, singleArgument)
		passed.list = argumentAfter(arguments, singleArgument)

		if isSpread(passed.receiver) {
			passed.firstGiven, passed.list = singleArgument, nil
		}

		return passed
	default:
		return nil
	}
}

// reflectArguments are the function and what it gets.
const reflectArguments = 2

// writtenAt is the argument that is written at a position, also a spread one, or nil.
func writtenAt(arguments []*shimast.Node, position int) *shimast.Node {
	if position < len(arguments) {
		return arguments[position]
	}

	return nil
}

// obligateIndirect records that what an indirect call passes on fulfils the parameters of the function
// that it runs.
func (prover *prover) obligateIndirect(node, callee, declaration *shimast.Node, arguments []value) {
	passed := indirectCallOf(node, callee, declaration)
	if passed == nil {
		return
	}

	functions := prover.analyzer.functionsRun(passed.function)
	if len(functions) == settings.EmptyLength || slices.ContainsFunc(functions, runsAnother) {
		prover.obligateUnknown(anythingShape(), prover.passedPlace(passed, node, passedArguments),
			"the function that "+nodeText(prover.file, passed.function)+" is")

		return
	}

	for _, function := range functions {
		if isStandardDeclaration(function.signature) {
			prover.obligateLibraryRun(passed, function.signature)

			continue
		}

		prover.obligateReceiver(passed, function, arguments)
		prover.obligateGiven(passed, runFunction{shape: function, isOnly: len(functions) == singleMember}, arguments)
	}
}

// passedArguments names everything that a call passes on, for messages.
const passedArguments = "arguments"

// runFunction is a function that an indirect call can run.
type runFunction struct {
	*shape

	// isOnly is set when the call can run no other one.
	isOnly bool
}

// functionsRun are the functions that the value of an expression can be.
func (analyzer *Analyzer) functionsRun(function *shimast.Node) []*shape {
	if isSpread(function) {
		// Nobody knows which element is the function.
		return nil
	}

	if made := analyzer.madeFunction(skipOuter(function)); made != nil {
		if functions := analyzer.calledFunctions(made); len(functions) > settings.EmptyLength {
			return functions
		}
	}

	return analyzer.calledFunctions(analyzer.shownFunctions(analyzer.checker.GetTypeAtLocation(function)))
}

// runsAnother reports whether a function is call, apply or bind itself, or runs another one in the same
// way: which one it runs depends on what this is.
func runsAnother(function *shape) bool {
	if !isStandardDeclaration(function.signature) {
		return false
	}

	standard := standardFunctionOf(function.signature)

	return slices.Contains(functionOwners(), standard.owner) && callsItsObject(standard.name) ||
		standard.owner == reflectNamespace && slices.Contains([]string{applyMethod, constructMethod}, standard.name)
}

// passedPlace is the place of what an indirect call passes on, for messages.
func (prover *prover) passedPlace(passed *indirectCall, node *shimast.Node, name string) place {
	return place{
		node: node,
		target: target(argumentPrefix+name, ofCallee+nodeText(prover.file, passed.function),
			passesPrefix+name, equalsText),
		path: "", condition: nil, optional: false, written: false,
	}
}

// obligateReceiver records that the object that a function gets as this is one of the type that its body
// relies on.
func (prover *prover) obligateReceiver(passed *indirectCall, function *shape, arguments []value) {
	if passed.makes || isClassLike(function.signature) {
		return
	}

	where := prover.passedPlace(passed, passed.node, thisKeyword)
	if passed.receiver != nil {
		where.node = passed.receiver
	}

	if stated := statedThis(function.signature); stated != nil {
		prover.obligateGivenThis(passed, prover.analyzer.shapeWithin(function.scope, stated.Type()), arguments, where)

		return
	}

	if canReadThis(function.signature) && !prover.analyzer.isOwnReceiver(passed) {
		prover.obligateUnknown(anythingShape(), where,
			"whether "+nodeText(prover.file, where.node)+" is the object that "+declarationName(function.signature)+
				" belongs to")
	}
}

// obligateGivenThis is obligateReceiver for a function that states the type of this.
func (prover *prover) obligateGivenThis(passed *indirectCall, declared *shape, arguments []value, where place) {
	if passed.receiver == nil || isSpread(passed.receiver) {
		prover.obligateUnknown(declared, where, "what "+nodeText(prover.file, passed.node)+" gives as this")

		return
	}

	prover.obligateShape(declared, arguments[slices.Index(passed.node.Arguments(), passed.receiver)], where)
}

// obligateStatedThis records that the object on which a function is called fulfils the type that the
// function states for this.
func (prover *prover) obligateStatedThis(callee, declaration *shimast.Node, receiver value) {
	stated := statedThis(declaration)
	if stated == nil || !isMemberAccess(callee) || isStandardDeclaration(declaration) {
		return
	}

	prover.obligateShape(prover.analyzer.shapeOf(stated.Type()), receiver, place{
		node: callee.Expression(),
		target: target(argumentPrefix+thisKeyword, ofCallee+nodeText(prover.file, callee),
			passesPrefix+thisKeyword, equalsText),
		path: "", condition: nil, optional: false, written: false,
	})
}

// canReadThis reports whether the body of a function can use this, or a body that is not seen can.
func canReadThis(function *shimast.Node) bool {
	switch function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindMethodSignature:
		return function.Body() == nil || containsThis(function.Body())
	default:
		return false
	}
}

// containsThis reports whether code uses this or super.
func containsThis(node *shimast.Node) bool {
	return node.Kind == shimast.KindThisKeyword || node.Kind == shimast.KindSuperKeyword ||
		node.ForEachChild(containsThis)
}

// isOwnReceiver reports whether a method gets an object of its own type: the one that it is read from, or
// one that TypeScript gives the type of the class or the interface.
func (analyzer *Analyzer) isOwnReceiver(passed *indirectCall) bool {
	if passed.receiver == nil || isSpread(passed.receiver) {
		return false
	}

	given, function := skipOuter(passed.receiver), skipOuter(passed.function)
	if !isMemberAccess(function) {
		return false
	}

	if isStableName(given) && analyzer.valueSymbol(given) == analyzer.valueSymbol(skipOuter(function.Expression())) {
		return true
	}

	shown := analyzer.checker.GetTypeAtLocation(passed.receiver)

	return shown.Flags()&shimchecker.TypeFlagsAnyOrUnknown == noFlags && outerAssertion(passed.receiver) == nil &&
		shown == analyzer.checker.GetTypeAtLocation(function.Expression())
}

func isStableName(expression *shimast.Node) bool { return expression.Kind == shimast.KindIdentifier }

// obligateGiven records that the arguments that are passed on fulfil the parameters of a function.
func (prover *prover) obligateGiven(passed *indirectCall, function runFunction, arguments []value) {
	given := passed.node.Arguments()

	switch {
	case passed.list == nil:
	case isSpread(passed.list):
		prover.obligateUnknown(anythingShape(), prover.passedPlace(passed, passed.list, passedArguments),
			"the elements of "+nodeText(prover.file, passed.list))
	default:
		prover.obligateGivenList(passed, function, arguments[slices.Index(given, passed.list)])
	}

	for index := passed.firstGiven; index < len(given); index++ {
		position := index - passed.firstGiven
		where := prover.passedPlace(passed, given[index], bracketedPosition(position))

		if isSpread(given[index]) {
			prover.obligateGivenElements(function, position, where)

			return
		}

		prover.obligateShape(prover.askedAt(function, position), arguments[index], where)
	}

	if passed.leaves && (passed.firstGiven < len(given) || statedThis(function.signature) != nil) {
		// The type of the new function has the parameters that are left without their conditions, also when
		// only the one of this is taken away.
		prover.obligateLeft(function, max(len(given)-passed.firstGiven, settings.FirstElement),
			prover.passedPlace(passed, passed.node, passedArguments),
			"what the function that "+nodeText(prover.file, passed.node)+" makes gets")
	}
}

// askedAt is the type that a function asks of the argument at a position. Which of several functions runs
// is not known, so a condition of one of them is not proven there.
func (prover *prover) askedAt(function runFunction, index int) *shape {
	parameters, _ := prover.analyzer.neededParameters(function.signature)
	if index < len(parameters) && hasNoType(parameters[index]) {
		return unresolvedShape()
	}

	asked, passed := prover.analyzer.positionShape(function.shape, parameters, index)
	if !passed {
		return anythingShape()
	}

	if !function.isOnly && prover.analyzer.hasConditions(asked) {
		return newShape(shapeUnsupported, asked.name)
	}

	return asked
}

// obligateGivenList is obligateGiven for a list that holds all arguments. The elements of a list that
// stands there are known one by one.
func (prover *prover) obligateGivenList(passed *indirectCall, function runFunction, list value) {
	where := prover.passedPlace(passed, passed.list, passedArguments)

	literal := skipOuter(passed.list)
	if list.array != nil && literal.Kind == shimast.KindArrayLiteralExpression &&
		!slices.ContainsFunc(literal.Elements(), isSpread) {
		for index, part := range prover.snapshotOf(list.array).parts {
			prover.obligateShape(prover.askedAt(function, index), part.value,
				prover.passedPlace(passed, literal.Elements()[index], bracketedPosition(index)))
		}

		return
	}

	parameters, _ := prover.analyzer.neededParameters(function.signature)
	if len(parameters) == singleMember && isRestParameter(parameters[settings.FirstElement]) {
		prover.obligateShape(arrayShape(prover.askedAt(function, settings.FirstElement)), list, where)

		return
	}

	prover.obligateGivenElements(function, settings.FirstElement, where)
}

func bracketedPosition(index int) string { return "[" + strconv.Itoa(index) + "]" }

// obligateGivenElements records that the elements of a list fulfil every parameter from a position on. Which
// one gets which element is not known.
func (prover *prover) obligateGivenElements(function runFunction, from int, where place) {
	prover.obligateLeft(function, from, where, "the elements of "+nodeText(prover.file, where.node))
}

// obligateLeft records that what the parameters from a position on get is not known.
func (prover *prover) obligateLeft(function runFunction, from int, where place, what string) {
	function.isOnly = true
	parameters, _ := prover.analyzer.neededParameters(function.signature)

	for index := from; index < len(parameters); index++ {
		asked := prover.askedAt(function, index)
		if prover.analyzer.hasConditions(asked) || !prover.analyzer.hasNoFunctionWithin(asked) {
			prover.obligateUnknown(asked, where, what)

			return
		}
	}
}

// obligateLibraryRun records that a function of the standard library, which runs with the object that it
// gets as this, breaks no condition of that object or of an argument, and that a function which it gets
// needs no condition for what it is called with.
func (prover *prover) obligateLibraryRun(passed *indirectCall, declaration *shimast.Node) {
	standard := standardFunctionOf(declaration)

	canBreak := prover.canBeBrokenByLibrary
	if isReading(standard) || standard.owner == readonlyArrayTypeName {
		canBreak = prover.canBeBrokenByReader
	}

	for _, given := range passed.node.Arguments() {
		if !canBreak(given) {
			continue
		}

		prover.obligateUnknown(anythingShape(), prover.passedPlace(passed, given, nodeText(prover.file, given)),
			"what "+nodeText(prover.file, passed.function)+" does with "+nodeText(prover.file, given))
	}
}

// canBeBrokenByLibrary reports whether a function of the standard library can break a condition with an
// argument. What a function that it calls writes into the object that it gets is followed with the object
// (exposeArguments).
func (prover *prover) canBeBrokenByLibrary(given *shimast.Node) bool {
	written := prover.objectType(given)
	if written == nil {
		written = prover.analyzer.givenFunctions(given)
	}

	return written != nil && prover.analyzer.canBeBroken(written, map[*shape]bool{})
}

// canBeBrokenByReader is canBeBrokenByLibrary for a function that only reads: it can break a condition
// only through a function that it calls.
func (prover *prover) canBeBrokenByReader(given *shimast.Node) bool {
	written := prover.analyzer.givenFunctions(given)

	return written != nil && prover.analyzer.canBeBroken(written, map[*shape]bool{}) &&
		slices.ContainsFunc(prover.analyzer.calledFunctions(written), prover.analyzer.needsCondition)
}

// needsCondition reports whether a function asks for more than a type of TypeScript of what it gets.
func (analyzer *Analyzer) needsCondition(function *shape) bool {
	needed, listed := analyzer.neededParameters(function.signature)

	return !listed || statedThis(function.signature) != nil || slices.ContainsFunc(needed,
		func(parameter *shimast.Node) bool {
			return parameter.Type() == nil ||
				analyzer.hasConditions(analyzer.shapeWithin(function.scope, parameter.Type()))
		})
}

// givenFunctions is the type of an argument that is a function, or nil.
func (analyzer *Analyzer) givenFunctions(given *shimast.Node) *shape {
	shown := analyzer.shownFunctions(analyzer.checker.GetTypeAtLocation(given))
	if len(analyzer.calledFunctions(shown)) == settings.EmptyLength {
		return nil
	}

	return shown
}

// functionBehind is the one function that an indirect call runs and that says what it gives back, or nil.
func (analyzer *Analyzer) functionBehind(node, declaration *shimast.Node) *shape {
	passed := indirectCallOf(node, skipOuter(node.Expression()), declaration)
	if passed == nil || passed.makes || passed.leaves {
		return nil
	}

	functions := analyzer.functionsRun(passed.function)
	if len(functions) != singleMember || isStandardDeclaration(functions[settings.FirstElement].signature) ||
		functions[settings.FirstElement].signature.Type() == nil {
		return nil
	}

	return functions[settings.FirstElement]
}

// indirectResult is what the function that an indirect call runs gives back, by its declared type.
func (prover *prover) indirectResult(node, declaration *shimast.Node) (value, bool) {
	run := prover.analyzer.functionBehind(node, declaration)
	if run == nil || prover.analyzer.isOpen(run.signature.Type()) {
		return unknownValue(), false
	}

	declared := prover.analyzer.shapeWithin(run.scope, run.signature.Type())
	if !prover.analyzer.showsFacts(declared) {
		return unknownValue(), false
	}

	return prover.returnedResult(declared, nodeText(prover.file, node), node), true
}

// isRunIndirectly reports whether an argument is the function that Reflect.apply or Reflect.construct runs.
// What it gets is compared with its own parameters.
func (analyzer *Analyzer) isRunIndirectly(argument *shimast.Node) bool {
	call := argument.Parent
	if call.Kind != shimast.KindCallExpression || !analyzer.declaredInStandardLibrary(call) {
		return false
	}

	passed := indirectCallOf(
		call, skipOuter(call.Expression()), analyzer.checker.GetResolvedSignature(call).Declaration())

	return passed != nil && passed.function == argument
}
