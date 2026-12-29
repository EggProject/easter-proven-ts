package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file says of an await whether it is proven to be done with the microtasks that are left.
// A timer and a request get their turn only when no microtask is left
// (https://html.spec.whatwg.org/multipage/webappapis.html#perform-a-microtask-checkpoint).

// silence says on which paths a wait is proven to be done with the microtasks. They stand in
// the order of what is known.
type silence int

const (
	// mayWaitOutside is a wait of which nothing is proven, or that never ends by itself.
	mayWaitOutside silence = iota
	// silentOnAPath is a wait that one path through its code ends with the microtasks.
	silentOnAPath
	alwaysSilent
)

// The functions of Promise that end with the first promise of a list that settles.
const (
	raceOfPromises = "race"
	anyOfPromises  = "any"
)

// silenceSearch asks what waits end with the microtasks. The answer about a function that is
// still looked for is that nothing is proven, so a round of questions follows each new fact.
type silenceSearch struct {
	analyzer *Analyzer
	known    map[*shimast.Node]silence
	asked    map[*shimast.Node]bool
}

// silenceOfRound is what is proven about the waits of a function that runForever calls.
func (analyzer *Analyzer) silenceOfRound(round *shimast.Node) (*silenceSearch, silence) {
	search := &silenceSearch{analyzer: analyzer, known: map[*shimast.Node]silence{}, asked: nil}

	for {
		before := len(search.known)
		known := sumOf(search.known)

		search.asked = map[*shimast.Node]bool{}
		answer := search.ofFunction(round)

		if len(search.known) == before && sumOf(search.known) == known {
			return search, answer
		}
	}
}

func sumOf(known map[*shimast.Node]silence) silence {
	sum := mayWaitOutside
	for _, answer := range known {
		sum += answer
	}

	return sum
}

// together is the answer for waits that all have to end. Two of them can be silent on paths that
// never come together, so nothing is proven then.
func together(answers ...silence) silence {
	joined := alwaysSilent

	for _, answer := range answers {
		if answer == mayWaitOutside || answer == silentOnAPath && joined == silentOnAPath {
			return mayWaitOutside
		}

		joined = min(joined, answer)
	}

	return joined
}

// oneOf is the answer for waits of which one path takes one.
func oneOf(answers ...silence) silence {
	switch {
	case slices.Min(answers) == alwaysSilent:
		return alwaysSilent
	case slices.Max(answers) == mayWaitOutside:
		return mayWaitOutside
	default:
		return silentOnAPath
	}
}

// ofAwaited is the answer for an await of an expression, or of nothing.
func (search *silenceSearch) ofAwaited(expression *shimast.Node) silence {
	if expression == nil {
		return alwaysSilent
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return oneOf(search.ofAwaited(choice.WhenTrue), search.ofAwaited(choice.WhenFalse))
	case shimast.KindBinaryExpression:
		return search.ofOperation(expression)
	case shimast.KindAwaitExpression:
		return together(search.ofAwaited(expression.Expression()), search.ofValue(expression))
	case shimast.KindObjectLiteralExpression:
		return search.ofObject(expression)
	case shimast.KindNewExpression:
		return search.ofNew(expression)
	case shimast.KindCallExpression:
		return search.ofCall(expression)
	default:
		return search.ofValue(expression)
	}
}

// ofValue is the answer for a value that is written there or that only its type describes. A
// Promise that is stored can wait for everything.
func (search *silenceSearch) ofValue(expression *shimast.Node) silence {
	isWritten := expression.Kind == shimast.KindArrayLiteralExpression || isFunctionExpression(expression) ||
		expression.Kind == shimast.KindRegularExpressionLiteral

	return answerFor(isWritten || isSettled(search.analyzer.checker.GetTypeAtLocation(expression)))
}

func answerFor(isSilent bool) silence {
	if isSilent {
		return alwaysSilent
	}

	return mayWaitOutside
}

// ofOperation is the answer for an operator that gives one of its sides.
func (search *silenceSearch) ofOperation(expression *shimast.Node) silence {
	operation := expression.AsBinaryExpression()

	switch operation.OperatorToken.Kind {
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return search.ofAwaited(operation.Right)
	case shimast.KindAmpersandAmpersandToken:
		// The left side is the value only when it converts to false, and then it is no object.
		if !search.analyzer.mayBeFalse(operation.Left) {
			return search.ofAwaited(operation.Right)
		}

		return oneOf(alwaysSilent, search.ofAwaited(operation.Right))
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		return oneOf(search.ofAwaited(operation.Left), search.ofAwaited(operation.Right))
	default:
		return search.ofValue(expression)
	}
}

// mayBeFalse reports whether the type of an expression has a value that converts to false
// (https://tc39.es/ecma262/#sec-toboolean).
func (analyzer *Analyzer) mayBeFalse(expression *shimast.Node) bool {
	return slices.ContainsFunc(membersOf(analyzer.checker.GetTypeAtLocation(expression)),
		func(part *shimchecker.Type) bool {
			if part.Flags()&(shimchecker.TypeFlagsLiteral|shimchecker.TypeFlagsBooleanLiteral) != noFlags {
				return slices.Contains([]string{`""`, "0", "-0", "0n", "false"}, analyzer.checker.TypeToString(part))
			}

			return part.Flags()&shimchecker.TypeFlagsPossiblyFalsy != noFlags
		})
}

// ofObject is the answer for an object that is written there: an await calls its method then.
func (search *silenceSearch) ofObject(object *shimast.Node) silence {
	if !search.analyzer.mayBeThenable(object) {
		return alwaysSilent
	}

	for _, member := range object.Properties() {
		if member.Name() == nil || nameText(member.Name()) != thenMethod {
			continue
		}

		function := member
		if member.Kind == shimast.KindPropertyAssignment {
			function = skipOuter(member.Initializer())
		}

		return search.ofExecutor(function)
	}

	return mayWaitOutside
}

// ofNew is the answer for a new object: a Promise, an object of the library, or one of a class
// of the project without a method then.
func (search *silenceSearch) ofNew(made *shimast.Node) silence {
	callee := skipOuter(made.Expression())

	switch {
	case search.analyzer.isPromiseObject(callee):
		if len(made.Arguments()) == settings.EmptyLength {
			return mayWaitOutside
		}

		return search.ofExecutor(search.writtenFunction(made.Arguments()[settings.FirstArgument]))
	case search.analyzer.isGlobalLibrary(callee):
		return answerFor(!search.analyzer.mayBeThenable(made))
	default:
		return mayWaitOutside
	}
}

// writtenFunction is the function that an expression writes or always names, or nil.
func (search *silenceSearch) writtenFunction(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)

	if isFunctionExpression(expression) {
		return expression
	}

	if expression.Kind != shimast.KindIdentifier {
		return nil
	}

	return search.analyzer.functionOfSymbol(search.analyzer.checker.GetSymbolAtLocation(expression))
}

// ofCall is the answer for what a call gives.
func (search *silenceSearch) ofCall(call *shimast.Node) silence {
	if functions := search.analyzer.functionsRun(call); len(functions) > settings.EmptyLength {
		answers := make([]silence, settings.EmptyLength, len(functions))
		for _, function := range functions {
			answers = append(answers, search.ofFunction(function))
		}

		return oneOf(answers...)
	}

	callee := skipOuter(call.Expression())
	name := accessedName(callee)

	switch {
	case name == nil || !search.analyzer.callsStandardLibrary(call):
		return search.ofValue(call)
	case search.analyzer.isPromiseObject(callee.Expression()):
		return search.ofPromiseCall(call, name.Text())
	case slices.Contains(promiseNames(), name.Text()):
		return search.ofReaction(call, callee.Expression())
	default:
		return search.ofValue(call)
	}
}

// ofReaction is the answer for then, catch and finally: the Promise behind them has to settle,
// and what their function gives.
func (search *silenceSearch) ofReaction(call, promise *shimast.Node) silence {
	answers := []silence{search.ofAwaited(promise)}

	for _, argument := range call.Arguments() {
		answers = append(answers, search.ofFunction(search.writtenFunction(argument)))
	}

	return together(answers...)
}

// ofPromiseCall is the answer for a function of Promise.
func (search *silenceSearch) ofPromiseCall(call *shimast.Node, name string) silence {
	arguments := call.Arguments()

	if name == resolveMethod && len(arguments) <= singleArgument {
		return together(search.ofEach(arguments)...)
	}

	if len(arguments) != singleArgument {
		return mayWaitOutside
	}

	list := skipOuter(arguments[settings.FirstArgument])
	if list.Kind != shimast.KindArrayLiteralExpression {
		return mayWaitOutside
	}

	answers := search.ofEach(list.Elements())

	switch name {
	case allMethod, allSettledMethod:
		return together(answers...)
	case raceOfPromises, anyOfPromises:
		return slices.Max(append(answers, mayWaitOutside))
	default:
		return mayWaitOutside
	}
}

// ofEach are the answers for the elements of a list. Those of a spread are not known.
func (search *silenceSearch) ofEach(elements []*shimast.Node) []silence {
	answers := make([]silence, settings.EmptyLength, len(elements))

	for _, element := range elements {
		if isSpread(element) {
			answers = append(answers, mayWaitOutside)
		} else {
			answers = append(answers, search.ofAwaited(element))
		}
	}

	return answers
}

// ofElements is the answer for a for await over an iterable, or a yield* of an async generator.
func (search *silenceSearch) ofElements(iterable *shimast.Node) silence {
	iterable = skipOuter(iterable)

	if iterable.Kind == shimast.KindArrayLiteralExpression {
		return together(search.ofEach(iterable.Elements())...)
	}

	if generator := search.analyzer.calledGenerator(iterable); generator != nil {
		return search.ofFunction(generator)
	}

	current := search.analyzer.checker.GetTypeAtLocation(iterable)

	return answerFor(current != nil && search.analyzer.isArrayLike(current) &&
		isSettled(search.analyzer.checker.GetElementTypeOfArrayType(current)))
}

// ofFunction is the answer for a wait for what a function gives, or nil: an async function waits
// at its own waits, and every other one only for what it returns.
func (search *silenceSearch) ofFunction(function *shimast.Node) silence {
	if function == nil || function.Body() == nil {
		return mayWaitOutside
	}

	if search.asked[function] {
		return search.known[function]
	}

	search.asked[function] = true

	answer := search.ofBody(function)
	if answer != mayWaitOutside {
		search.known[function] = answer
	}

	return answer
}

func (search *silenceSearch) ofBody(function *shimast.Node) silence {
	body := function.Body()
	waitOf := func(node *shimast.Node) (silence, bool) { return search.waitIn(function, node) }

	paths := search.analyzer.newPathSearch(func(node *shimast.Node) bool {
		answer, isWait := waitOf(node)

		return isWait && answer == mayWaitOutside
	})

	if body.Kind != shimast.KindBlock {
		if isAsync(function) && paths.always(body) {
			return mayWaitOutside
		}

		return search.weakened(function, search.ofAwaited(body))
	}

	if left := paths.in(body); !left.falls && !left.returns {
		return mayWaitOutside
	}

	return search.weakened(function, alwaysSilent)
}

// weakened is the answer for a function that has a silent path: another one can wait.
func (search *silenceSearch) weakened(function *shimast.Node, answer silence) silence {
	if answer == alwaysSilent && holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		wait, isWait := search.waitIn(function, node)

		return isWait && wait != alwaysSilent
	}) {
		return silentOnAPath
	}

	return answer
}

// waitIn is the answer for a node of a function, and whether the one who waits for the function
// waits there.
func (search *silenceSearch) waitIn(function, node *shimast.Node) (silence, bool) {
	if node.Kind == shimast.KindReturnStatement {
		return search.ofAwaited(node.Expression()), true
	}

	if !isAsync(function) {
		return alwaysSilent, false
	}

	switch node.Kind {
	case shimast.KindAwaitExpression:
		return search.ofAwaited(node.Expression()), true
	case shimast.KindYieldExpression:
		if node.AsYieldExpression().AsteriskToken != nil {
			return search.ofElements(node.Expression()), true
		}

		return search.ofAwaited(node.Expression()), true
	case shimast.KindForOfStatement:
		if isForAwait(node) {
			return search.ofElements(node.Expression()), true
		}
	case shimast.KindVariableDeclarationList:
		if node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing {
			return search.ofDisposal(node), true
		}
	default:
	}

	return alwaysSilent, false
}

// ofDisposal is the answer for await using: null and undefined have nothing to dispose
// (https://tc39.es/proposal-explicit-resource-management/#sec-dispose).
func (search *silenceSearch) ofDisposal(list *shimast.Node) silence {
	var answers []silence

	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		answers = append(answers, answerFor(declaration.Initializer() != nil && all(
			membersOf(search.analyzer.checker.GetTypeAtLocation(declaration.Initializer())),
			func(part *shimchecker.Type) bool { return part.Flags()&absentFlags != noFlags })))
	}

	return together(answers...)
}

// ofExecutor is the answer for a Promise whose executor is a function, or nil, and for an object
// whose method then is that function: it is silent where the code settles the Promise at once.
func (search *silenceSearch) ofExecutor(function *shimast.Node) silence {
	if function == nil || function.Body() == nil || len(function.Parameters()) == settings.EmptyLength ||
		isGenerator(function) {
		return mayWaitOutside
	}

	settle := function.Parameters()[settings.FirstElement]
	if settle.Name().Kind != shimast.KindIdentifier || settle.AsParameterDeclaration().DotDotDotToken != nil ||
		search.analyzer.isAssignedAnywhere(settle.Symbol()) {
		return mayWaitOutside
	}

	return search.settledIn(function, function)
}

// settledIn is the answer for the code of a function that runs with the functions of an
// executor. A path ends where one of them settles the Promise, because the first one counts, or
// where the code waits.
func (search *silenceSearch) settledIn(function, executor *shimast.Node) silence {
	isSettledThere, isOpen := false, false

	ends := func(node *shimast.Node) (silence, bool) {
		if answer, isSettling := search.settling(node, executor); isSettling {
			return answer, true
		}

		answer, isWait := search.waitIn(function, node)

		return mayWaitOutside, isWait && answer == mayWaitOutside && node.Kind != shimast.KindReturnStatement
	}

	paths := search.analyzer.newPathSearch(func(node *shimast.Node) bool {
		_, isEnd := ends(node)

		return isEnd
	})
	paths.reached = func(node *shimast.Node) {
		if answer, isEnd := ends(node); isEnd {
			isSettledThere = isSettledThere || answer != mayWaitOutside
			isOpen = isOpen || answer != alwaysSilent
		}
	}

	if body := function.Body(); body.Kind == shimast.KindBlock {
		left := paths.in(body)
		isOpen = isOpen || left.falls || left.returns
	} else {
		isOpen = !paths.always(body) || isOpen
	}

	switch {
	case !isSettledThere:
		return mayWaitOutside
	case isOpen:
		return silentOnAPath
	default:
		return alwaysSilent
	}
}

// settling is the answer for a node that settles the Promise of an executor, and whether it is
// one: a call of a parameter, or queueMicrotask with it or with a function that calls it.
func (search *silenceSearch) settling(node, executor *shimast.Node) (silence, bool) {
	const deferring = "queueMicrotask"

	if node.Kind != shimast.KindCallExpression {
		return mayWaitOutside, false
	}

	callee := skipOuter(node.Expression())
	if parameter := search.parameterNamed(callee, executor); parameter != notFound {
		if parameter != settings.FirstArgument {
			return mayWaitOutside, true
		}

		return together(search.ofEach(node.Arguments())...), true
	}

	if callee.Kind != shimast.KindIdentifier || callee.Text() != deferring || !search.analyzer.isPlatformName(callee) ||
		len(node.Arguments()) != singleArgument {
		return mayWaitOutside, false
	}

	callback := skipOuter(node.Arguments()[settings.FirstArgument])
	if search.parameterNamed(callback, executor) == settings.FirstArgument {
		return alwaysSilent, true
	}

	if !isFunctionExpression(callback) {
		return mayWaitOutside, false
	}

	answer := search.settledIn(callback, executor)

	return answer, answer != mayWaitOutside
}

// parameterNamed is the position of the parameter that an expression names, or notFound.
func (search *silenceSearch) parameterNamed(expression, function *shimast.Node) int {
	if expression.Kind != shimast.KindIdentifier {
		return notFound
	}

	symbol := search.analyzer.checker.GetSymbolAtLocation(expression)

	return slices.IndexFunc(function.Parameters(), func(parameter *shimast.Node) bool {
		return symbol != nil && parameter.Symbol() == symbol
	})
}
