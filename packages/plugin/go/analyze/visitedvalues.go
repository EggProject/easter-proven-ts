package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueQuestion asks whether every value at the end of a path from an expression was there before the
// walk.
type valueQuestion struct {
	node *shimast.Node
	// read is the place whose content a question of readsOld is about. It is empty for a question of
	// leadsToOld, whose path can start with the same place: that one does not ask what is stored there.
	read valuePlace
	path string
}

// isOld reports whether every value that an expression can have in the walk was there when the walk
// started: an object that the walk does not make, or a text or a number that it does not calculate.
// Only finitely many values are there at any moment.
func (walk *visitedWalk) isOld(expression *shimast.Node) bool {
	return walk.leadsToOld(expression, nil)
}

// leadsToOld is isOld for the value at the end of a path. It follows the expression back to the places
// that make its value while the walk runs. What the walk stores into an object later is asked where the
// object is read (readsOld). A question that is still open counts as proven: every step from an answer
// to the next one goes to an earlier moment of the walk, and at its start all values are old.
func (walk *visitedWalk) leadsToOld(expression *shimast.Node, path valuePath) bool {
	expression = skipOuter(expression)
	if !walk.has(expression) {
		return true
	}

	return walk.ask(valueQuestion{node: expression, read: "", path: path.text()}, func() bool {
		return walk.ofForm(expression, path)
	})
}

// ask answers a question once.
func (walk *visitedWalk) ask(question valueQuestion, answer func() bool) bool {
	if known, isKnown := walk.values[question]; isKnown {
		return known
	}

	walk.values[question] = true
	walk.questions++

	if walk.questions > settings.VisitedQuestionLimit || !answer() {
		// What rested on the open question may be wrong, so every answer yes is asked again.
		maps.DeleteFunc(walk.values, func(_ valueQuestion, isOld bool) bool { return isOld })
		walk.values[question] = false

		return false
	}

	return true
}

func (walk *visitedWalk) ofForm(expression *shimast.Node, path valuePath) bool {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return walk.ofVariable(walk.found.analyzer.valueSymbol(expression), path)
	case shimast.KindThisKeyword:
		return walk.ofReceiver(expression, path)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return walk.ofMember(expression, path)
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return walk.leadsToOld(choice.WhenTrue, path) && walk.leadsToOld(choice.WhenFalse, path)
	case shimast.KindBinaryExpression:
		return walk.ofOperation(expression.AsBinaryExpression(), path)
	case shimast.KindCallExpression:
		return walk.ofCall(expression, path)
	default:
		return walk.ofNew(expression, path)
	}
}

// ofNew is ofForm for an expression whose value comes from no other place of the program.
func (walk *visitedWalk) ofNew(expression *shimast.Node, path valuePath) bool {
	return isWrittenValue(expression) || walk.isPartOfNew(expression, path) ||
		expression.Kind == shimast.KindAwaitExpression && walk.ofAwaited(skipOuter(expression.Expression()), path)
}

// isPartOfNew reports whether the value at the end of a path from something that the walk makes was there.
func (walk *visitedWalk) isPartOfNew(made *shimast.Node, path valuePath) bool {
	return len(path) > settings.EmptyLength && (isCalculatedText(made) && !path.readsLength() ||
		path.everyFirst(func(place valuePlace, rest valuePath) bool { return walk.ofMade(made, place, rest) }))
}

// ofAwaited follows what a function outside of the program promises.
func (walk *visitedWalk) ofAwaited(call *shimast.Node, path valuePath) bool {
	return call.Kind == shimast.KindCallExpression && walk.asksOutside(call) &&
		len(walk.found.edges.runsAt(call)) == settings.EmptyLength && walk.leadsToOld(call, path)
}

// isWrittenValue reports whether an expression has one of the finitely many values that the program
// writes down, or true or false.
func isWrittenValue(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindStringLiteral, shimast.KindNumericLiteral, shimast.KindBigIntLiteral,
		shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		shimast.KindNullKeyword, shimast.KindTypeOfExpression, shimast.KindVoidExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		return expression.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken
	default:
		return false
	}
}

func (walk *visitedWalk) ofOperation(operation *shimast.BinaryExpression, path valuePath) bool {
	switch operator := operation.OperatorToken.Kind; {
	case givesRight(operator):
		return walk.leadsToOld(operation.Right, path)
	case givesEither(operator):
		return walk.leadsToOld(operation.Left, path) && walk.leadsToOld(operation.Right, path)
	default:
		// What an operator calculates is no object: it has only its length and its characters, and there
		// are finitely many characters.
		return isComparison(operator) || len(path) > settings.EmptyLength && !path.readsLength()
	}
}

// isCalculatedText reports whether an expression gives a new text or a new number.
func isCalculatedText(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindTemplateExpression, shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	default:
		return false
	}
}

// isComparison reports whether an operator gives true or false.
func isComparison(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken,
		shimast.KindEqualsEqualsToken, shimast.KindExclamationEqualsToken, shimast.KindLessThanToken,
		shimast.KindLessThanEqualsToken, shimast.KindGreaterThanToken, shimast.KindGreaterThanEqualsToken,
		shimast.KindInKeyword, shimast.KindInstanceOfKeyword:
		return true
	default:
		return false
	}
}

// ofVariable follows the declaration of a variable and everything that the walk writes into it.
func (walk *visitedWalk) ofVariable(symbol *shimast.Symbol, path valuePath) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		// Only undefined has no declaration.
		return symbol != nil && symbol.Name() == undefinedName
	}

	declaration := singleDeclarationOf(symbol)

	return declaration != nil && walk.found.analyzer.isProjectFile(sourceFileOf(declaration)) &&
		walk.ofDeclaration(declaration, path) &&
		walk.found.analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
			return !isWriteTarget(mention) || isDeclaredName(mention) || !walk.has(mention) ||
				walk.ofWrite(mention, path)
		})
}

// ofWrite follows what a write gives its variable.
func (walk *visitedWalk) ofWrite(target *shimast.Node, path valuePath) bool {
	if value := assignedPlainly(target); value != nil {
		return walk.leadsToOld(value, path)
	}

	return calculatesValue(target) && len(path) > settings.EmptyLength && !path.readsLength()
}

// calculatesValue reports whether a write such as sum += 1 or sum++ gives its variable a new number or
// text.
func calculatesValue(target *shimast.Node) bool {
	switch written := withOuter(target).Parent; written.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		operation := written.AsBinaryExpression()
		operator := operation.OperatorToken.Kind

		return skipOuter(operation.Left) == skipOuter(target) && operator != shimast.KindEqualsToken &&
			!isLogicalAssignment(operator)
	default:
		return false
	}
}

func (walk *visitedWalk) ofDeclaration(declaration *shimast.Node, path valuePath) bool {
	switch declaration.Kind {
	case shimast.KindParameter:
		return declaration.Name().Kind == shimast.KindIdentifier && walk.ofParameter(declaration, path)
	case shimast.KindBindingElement:
		return walk.ofBinding(declaration, path)
	case shimast.KindVariableDeclaration:
		switch {
		case !walk.has(declaration):
			return true
		case declaration.Initializer() != nil:
			return walk.leadsToOld(declaration.Initializer(), path)
		default:
			return walk.ofHead(declaration, path)
		}
	default:
		return false
	}
}

// ofHead follows a variable without a value of its own: a loop can give it one.
func (walk *visitedWalk) ofHead(declaration *shimast.Node, path valuePath) bool {
	if source := walk.iteratedBy(declaration); source != nil {
		return walk.readsOld(source, elementPlace, path)
	}

	if loop := declaration.Parent.Parent; loop.Kind == shimast.KindForInStatement {
		return walk.readsOld(loop.Expression(), fieldNamePlace, path)
	}

	return !isInHead(declaration)
}

// iteratedBy is what a for...of reads whose head declares a variable, or nil.
func (*visitedWalk) iteratedBy(declaration *shimast.Node) *shimast.Node {
	loop := declaration.Parent.Parent
	if loop.Kind != shimast.KindForOfStatement || loop.AsForInOrOfStatement().AwaitModifier != nil {
		return nil
	}

	return loop.Expression()
}

// isInHead reports whether a loop or a catch gives a variable its value.
func isInHead(declaration *shimast.Node) bool {
	return declaration.Parent.Kind == shimast.KindCatchClause ||
		declaration.Parent.Parent.Kind == shimast.KindForOfStatement
}

// ofParameter follows what the calls in the walk give to a parameter.
func (walk *visitedWalk) ofParameter(parameter *shimast.Node, path valuePath) bool {
	return walk.everyArgument(parameter, givenAnswers{
		ofValue:     func(value *shimast.Node) bool { return walk.leadsToOld(value, path) },
		ofElementIn: func(list *shimast.Node) bool { return walk.readsOld(list, elementPlace, path) },
	})
}

// givenAnswers answer a question about what a parameter gets: a value, or an element of a list.
type givenAnswers struct {
	ofValue, ofElementIn func(expression *shimast.Node) bool
}

// everyArgument reports whether something holds for each expression that a call in the walk gives to a
// parameter, and for its default value. Code that the program does not show may give everything.
func (walk *visitedWalk) everyArgument(parameter *shimast.Node, answers givenAnswers) bool {
	function := parameter.Parent
	if !bindsPlainly(parameter) {
		return false
	}

	if given := walk.callbackOfList(function); given != nil {
		return !walk.has(withOuter(function).Parent) || parameter.Initializer() == nil &&
			slices.Index(parametersOf(function), parameter) == given.position && answers.ofElementIn(given.list)
	}

	return (parameter.Initializer() == nil || answers.ofValue(parameter.Initializer())) &&
		!walk.isRunUnseen(function) &&
		!slices.ContainsFunc(walk.callersIn(function), func(run codeRun) bool {
			return !walk.givesTo(run, parameter, answers)
		})
}

// bindsPlainly reports whether a parameter of a function gets exactly one argument, which no other name
// reads.
func bindsPlainly(parameter *shimast.Node) bool {
	return !isRestParameter(parameter) && isCode(parameter.Parent) && !mentionsArguments(parameter.Parent)
}

// isRunUnseen reports whether a function runs in the walk without a call that the program shows.
func (walk *visitedWalk) isRunUnseen(function *shimast.Node) bool {
	return walk.isHandedOut(function) || len(walk.callersIn(function)) == settings.EmptyLength &&
		(walk.codes[function] || walk.found.analyzer.recursion.graph.isInlined(function))
}

// callbackOfList is the call of a method of a list whose callback a function is, or nil.
func (walk *visitedWalk) callbackOfList(function *shimast.Node) *callbackCall {
	call := withOuter(function).Parent
	if !isFunctionExpression(function) || call.Kind != shimast.KindCallExpression ||
		withOuter(function) == call.Expression() {
		return nil
	}

	given := walk.found.callbackCall(call)
	if given == nil || skipOuter(given.callback) != function {
		return nil
	}

	return given
}

// givesTo is everyArgument for one call.
func (walk *visitedWalk) givesTo(run codeRun, parameter *shimast.Node, answers givenAnswers) bool {
	switch argument := walk.found.argumentOf(run, parameter); {
	case argument.value == nil:
		return argument.isKnown
	case run.direct:
		return answers.ofValue(argument.value)
	default:
		return answers.ofElementIn(argument.value)
	}
}

// isHandedOut reports whether the walk runs code that the program does not show and that got a
// function from the program.
func (walk *visitedWalk) isHandedOut(function *shimast.Node) bool {
	return walk.givesFunctions() && slices.Contains(walk.found.handedFunctions(), function)
}

// ofReceiver follows the objects on which the walk calls the method around a this.
func (walk *visitedWalk) ofReceiver(this *shimast.Node, path valuePath) bool {
	method := outerFunction(this)
	for method != nil && method.Kind == shimast.KindArrowFunction {
		method = outerFunction(method)
	}

	if method == nil || method.Kind != shimast.KindMethodDeclaration || walk.isHandedOut(method) {
		return false
	}

	return !slices.ContainsFunc(walk.callersIn(method), func(run codeRun) bool {
		object := walk.receiverOf(run)

		return object == nil || !walk.leadsToOld(object, path)
	})
}

// receiverOf is the object on which a call runs a method, or nil when the program does not show it.
func (walk *visitedWalk) receiverOf(run codeRun) *shimast.Node {
	if !run.direct || run.site.Kind != shimast.KindCallExpression ||
		walk.found.analyzer.declarationOfCall(run.site) == nil {
		return nil
	}

	callee := skipOuter(run.site.Expression())
	if !isMemberAccess(callee) || callee.Expression().Kind == shimast.KindSuperKeyword {
		return nil
	}

	return callee.Expression()
}

// ofBinding follows the field or the element that a pattern reads.
func (walk *visitedWalk) ofBinding(element *shimast.Node, path valuePath) bool {
	if !walk.has(element) {
		return true
	}

	if element.AsBindingElement().DotDotDotToken != nil ||
		element.Initializer() != nil && !walk.leadsToOld(element.Initializer(), path) ||
		!walk.readsPlainly(element) {
		return false
	}

	place, _ := walk.found.placeInPattern(element)

	return walk.inPattern(element.Parent, valuePlace(place), path)
}

// readsPlainly reports whether a name of a pattern reads a field, or an element of a list, without code of
// the program and without something that the library makes at the read.
func (walk *visitedWalk) readsPlainly(element *shimast.Node) bool {
	analyzer, pattern := walk.found.analyzer, element.Parent
	if pattern.Kind != shimast.KindObjectBindingPattern {
		return analyzer.isAlwaysList(analyzer.checker.GetTypeAtLocation(pattern))
	}

	name, isKnown := walk.found.bindingName(element)

	return isKnown && !walk.isOfLibrary(walk.found.bindingSymbol(element)) &&
		len(analyzer.accessorsNamed(name, readAccess, pattern)) == settings.EmptyLength
}

// inPattern asks for a part of what a pattern takes apart.
func (walk *visitedWalk) inPattern(pattern *shimast.Node, place valuePlace, path valuePath) bool {
	declaration := pattern.Parent

	answers := givenAnswers{
		ofValue:     func(value *shimast.Node) bool { return walk.readsOld(value, place, path) },
		ofElementIn: func(list *shimast.Node) bool { return walk.readsPart(list, place, path) },
	}

	switch {
	case declaration.Kind == shimast.KindParameter:
		return walk.everyArgument(declaration, answers)
	case declaration.Kind != shimast.KindVariableDeclaration:
		return false
	case declaration.Initializer() != nil:
		return answers.ofValue(declaration.Initializer())
	default:
		source := walk.iteratedBy(declaration)

		return source != nil && answers.ofElementIn(source)
	}
}

// readsPart asks for a part of each element of a list. A Map gives pairs of a key and a value, and so
// does Object.entries.
func (walk *visitedWalk) readsPart(source *shimast.Node, place valuePlace, path valuePath) bool {
	if pairs := walk.pairsOf(source); pairs.object != nil {
		return place == zeroText && walk.readsOld(pairs.object, pairs.keys, path) ||
			place == oneText && walk.readsOld(pairs.object, pairs.results, path)
	}

	parts, isKnown := walk.elementsHeldBy(source)

	return isKnown && walk.areStoredOld(parts, place, path) && walk.readsOld(source, elementPlace, path.behind(place))
}

// elementsHeldBy are the objects that a list can have, or false when the program has more ways for its
// values than are followed.
func (walk *visitedWalk) elementsHeldBy(source *shimast.Node) ([]*entity, bool) {
	flow, held := walk.found.analyzer.givenFlow(), walk.heldBy(source)
	parts := newCell()

	for _, list := range held {
		// The first question makes the cell, and spread fills it.
		flow.contentsOf(list)
	}

	flow.spread()

	if flow.isLost() {
		return nil, false
	}

	for _, list := range held {
		parts.inOrder = append(parts.inOrder, flow.contentsOf(list).inOrder...)
	}

	return parts.expanded(), true
}

const oneText = "1"

// pairedParts are an object whose keys and values a list or an iterator gives in pairs.
type pairedParts struct {
	object        *shimast.Node
	keys, results valuePlace
}

// pairsOf reads what gives pairs: a Map, map.entries() or Object.entries(object).
func (walk *visitedWalk) pairsOf(source *shimast.Node) pairedParts {
	source = skipOuter(source)
	if walk.isMap(source) {
		return pairedParts{object: source, keys: mapKeyPlace, results: mapResultPlace}
	}

	if !isMethodCall(source, entriesMethod) {
		return pairedParts{object: nil, keys: "", results: ""}
	}

	object := skipOuter(source.Expression()).Expression()

	switch {
	case walk.isMap(object):
		return pairedParts{object: object, keys: mapKeyPlace, results: mapResultPlace}
	case len(source.Arguments()) == singleArgument && walk.found.isLibraryObject(object, objectTypeName):
		return pairedParts{
			object: source.Arguments()[settings.FirstArgument], keys: fieldNamePlace, results: everyFieldPlace,
		}
	default:
		return pairedParts{object: nil, keys: "", results: ""}
	}
}

func (walk *visitedWalk) isMap(expression *shimast.Node) bool {
	return walk.isTyped(walk.found.analyzer.presentType(expression), mapTypeName, readonlyMapTypeName)
}

// isTyped reports whether a type is one of the library with one of some names.
func (*visitedWalk) isTyped(current *shimchecker.Type, names ...string) bool {
	return current != nil && current.Symbol() != nil && slices.Contains(names, current.Symbol().Name()) &&
		slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
			return isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// isOfLibrary reports whether the library declares a member: what it gives can be new at each read,
// such as the length of a list.
func (*visitedWalk) isOfLibrary(member *shimast.Symbol) bool {
	return member == nil || slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		return isPlatformFile(sourceFileOf(declaration))
	})
}

// ofMember follows an element or the value under a key.
func (walk *visitedWalk) ofMember(access *shimast.Node, path valuePath) bool {
	analyzer, object := walk.found.analyzer, access.Expression()

	if name, isKnown := analyzer.accessedName(access); isKnown && !isNumberName(name) {
		return walk.ofNamedMember(access, path)
	}

	if analyzer.holdsAccessor(access) || object.Kind == shimast.KindSuperKeyword {
		return false
	}

	current := analyzer.presentType(object)
	if current == nil || isPrimitiveType(current) {
		return false
	}

	place, isKnown := walk.placeUnder(access.AsElementAccessExpression().ArgumentExpression, current)

	return isKnown && walk.readsOld(object, place, path)
}

// ofNamedMember is ofMember for a field.
func (walk *visitedWalk) ofNamedMember(access *shimast.Node, path valuePath) bool {
	analyzer := walk.found.analyzer
	name, _ := analyzer.accessedName(access)

	return !walk.isOfLibrary(walk.found.memberSymbol(access, name)) &&
		len(analyzer.accessorsNamed(name, readAccess, access.Expression())) == settings.EmptyLength &&
		walk.readsOld(access.Expression(), valuePlace(name), path)
}

// placeUnder is the place that a key in brackets reads from an object of a type.
func (walk *visitedWalk) placeUnder(key *shimast.Node, current *shimchecker.Type) (valuePlace, bool) {
	key = skipOuter(key)

	switch {
	case !walk.found.analyzer.isAlwaysList(current):
		return everyFieldPlace, true
	case key.Kind == shimast.KindNumericLiteral:
		return valuePlace(key.Text()), true
	default:
		return elementPlace, walk.found.analyzer.isNumberType(key)
	}
}

// ofCall follows what a call gives back.
func (walk *visitedWalk) ofCall(call *shimast.Node, path valuePath) bool {
	found, callee := walk.found, skipOuter(call.Expression())

	if !isMemberAccess(callee) || !found.analyzer.callsStandardLibrary(call) {
		return walk.everyAnswer(call, func(value *shimast.Node) bool { return walk.leadsToOld(value, path) })
	}

	name, _ := found.analyzer.accessedName(callee)
	object := callee.Expression()

	switch {
	case slices.Contains(partsOfLists(), name):
		return found.isPlainArray(object) && walk.readsOld(object, elementPlace, path)
	case name == getMethod:
		return walk.isLibrarySet(object) && walk.readsOld(object, mapResultPlace, path)
	case slices.Contains([]string{hasMethod, includesMethod, someMethod, everyMethod}, name):
		return true
	default:
		return walk.isPartOfNew(call, path)
	}
}

// everyAnswer reports whether something holds for all values that a call can give back.
func (walk *visitedWalk) everyAnswer(call *shimast.Node, holds func(value *shimast.Node) bool) bool {
	runs := walk.found.edges.runsAt(call)
	isKnown := areKnown(runs) && !walk.found.openCalls()[call] || walk.asksOutside(call) &&
		(len(runs) == settings.EmptyLength || areKnown(runs))

	return isKnown && !walk.found.analyzer.isUndecidedCall(call) &&
		!slices.ContainsFunc(runs, func(run codeRun) bool {
			return !walk.found.givesResultsAtOnce(run.code) || !allHold(resultsIn(run.code), holds)
		})
}

// asksOutside reports whether a call runs a function that code outside of the program gave, or one that
// the program shows. What only the other code can do is counted while a loop runs, and fills the stack
// in a recursion.
func (walk *visitedWalk) asksOutside(call *shimast.Node) bool {
	callees := walk.heldBy(call.Expression())

	return walk.found.openCalls()[call] && (walk.loop != nil || !walk.isEverything) &&
		slices.ContainsFunc(callees, func(callee *entity) bool { return callee.kind == outsideEntity }) &&
		!slices.ContainsFunc(callees, func(callee *entity) bool {
			return callee.kind != outsideEntity && callee.kind != functionEntity
		})
}

func allHold(values []*shimast.Node, holds func(value *shimast.Node) bool) bool {
	return !slices.ContainsFunc(values, func(value *shimast.Node) bool { return !holds(value) })
}

// readsOld reports whether what a read of a place of an object gives, or the value at the end of a path
// behind it, was there before the walk: neither a later write of the walk nor the code that made the
// object put anything else there.
func (walk *visitedWalk) readsOld(container *shimast.Node, place valuePlace, path valuePath) bool {
	container = skipOuter(container)
	question := valueQuestion{node: container, read: place, path: path.text()}

	return walk.ask(question, func() bool {
		if place == elementPlace && !walk.hasLastingElements(container) {
			return walk.ofIterator(container, path)
		}

		return walk.areStoredOld(walk.heldBy(container), place, path) && walk.leadsToOld(container, path.behind(place))
	})
}

// hasLastingElements reports whether an object gives the same elements each time: a list or a Set. A Map
// gives new pairs, and an iterator what its code calculates.
func (walk *visitedWalk) hasLastingElements(container *shimast.Node) bool {
	analyzer := walk.found.analyzer
	current := analyzer.presentType(container)

	return analyzer.isAlwaysList(current) && walk.found.isPlainArray(container) ||
		walk.isTyped(current, setTypeName, readonlySetTypeName) && walk.isLibrarySet(container)
}

// ofIterator follows what a call such as map.keys() or list.values() gives, read where it is made.
func (walk *visitedWalk) ofIterator(call *shimast.Node, path valuePath) bool {
	if !walk.found.callsPlainMethod(call) {
		return false
	}

	object := skipOuter(call.Expression()).Expression()

	switch isValues := isMethodCall(call, valuesMethod); {
	case !walk.isMap(object):
		return isValues && walk.hasLastingElements(object) && walk.readsOld(object, elementPlace, path)
	case isValues:
		return walk.isLibrarySet(object) && walk.readsOld(object, mapResultPlace, path)
	default:
		return isMethodCall(call, keysMethod) && walk.isLibrarySet(object) && walk.readsOld(object, mapKeyPlace, path)
	}
}

// callsPlainMethod reports whether an expression calls a method of the library without an argument.
func (found *structures) callsPlainMethod(call *shimast.Node) bool {
	return call.Kind == shimast.KindCallExpression && isMemberAccess(skipOuter(call.Expression())) &&
		found.analyzer.callsStandardLibrary(call) && len(call.Arguments()) == settings.EmptyLength
}

// areStoredOld reports whether what the walk stores at a place of some objects was there before.
func (walk *visitedWalk) areStoredOld(objects []*entity, place valuePlace, path valuePath) bool {
	index := walk.found.storesIndex()

	return !slices.ContainsFunc(index.general, walk.has) && !walk.hasOtherCopies(place) &&
		!slices.ContainsFunc(index.storedAt(place), func(stored storedValue) bool {
			return walk.has(stored.place) && walk.meets(stored.object, objects) && !walk.isStoredOld(stored.value, path)
		}) && walk.areInsertedOld(objects, place, path) && (place != fieldNamePlace || walk.areNamesOld(objects))
}

func (walk *visitedWalk) isStoredOld(value *shimast.Node, path valuePath) bool {
	switch {
	case value == nil:
		return false
	case isSpread(value):
		return walk.readsOld(value.Expression(), elementPlace, path)
	default:
		return walk.leadsToOld(value, path)
	}
}

// storedAt are the values that the program stores at a place.
func (index *storeIndex) storedAt(place valuePlace) []storedValue {
	switch {
	case place == everyFieldPlace:
		all := slices.Clone(index.unnamed)
		for _, stored := range index.named {
			all = append(all, stored...)
		}

		return slices.Concat(all, index.elements)
	case place == elementPlace:
		return slices.Concat(index.elements, index.unnamed, index.numbered())
	case place.isElement():
		return slices.Concat(index.elements, index.unnamed, index.named[string(place)])
	case place.isNamed():
		return slices.Concat(index.named[string(place)], index.unnamed)
	default:
		return nil
	}
}

// numbered are the values that are stored under a name that is a number.
func (index *storeIndex) numbered() []storedValue {
	var all []storedValue

	for name, stored := range index.named {
		if isNumberName(name) {
			all = append(all, stored...)
		}
	}

	return all
}

// areInsertedOld is areStoredOld for what the walk puts into a Set or a Map.
func (walk *visitedWalk) areInsertedOld(objects []*entity, place valuePlace, path valuePath) bool {
	isHeld := func(inserted *insertion) bool {
		return walk.has(inserted.call) && walk.meets(inserted.kept, objects)
	}
	insertions := walk.found.storesIndex().insertions

	switch place {
	case mapResultPlace:
		return !slices.ContainsFunc(insertions, func(inserted *insertion) bool {
			return inserted.isMap && isHeld(inserted) && !walk.isStoredOld(inserted.result, path)
		})
	case elementPlace, mapKeyPlace:
		return !slices.ContainsFunc(insertions, func(inserted *insertion) bool {
			return isHeld(inserted) && !walk.isStoredOld(inserted.value, path)
		})
	default:
		return true
	}
}

// areNamesOld reports whether every name that the walk gives a field of some objects was there before. A
// list that gets an element gets the name of its place too.
func (walk *visitedWalk) areNamesOld(objects []*entity) bool {
	index := walk.found.storesIndex()

	return !slices.ContainsFunc(slices.Concat(index.unnamed, index.elements), func(stored storedValue) bool {
		return walk.has(stored.place) && walk.meets(stored.object, objects) &&
			(stored.key == nil || !walk.isOld(stored.key))
	})
}

// hasOtherCopies reports whether a pattern or an element of JSX in the walk copies fields: its object
// has no place of its own.
func (walk *visitedWalk) hasOtherCopies(place valuePlace) bool {
	return !place.isElement() && slices.ContainsFunc(walk.found.storesIndex().copies, func(copied *shimast.Node) bool {
		return copied.Kind != shimast.KindObjectLiteralExpression && walk.has(copied)
	})
}

// isNoPlaceOfList reports whether a new list has nothing at a place: it has elements and a length. What
// the program stores there later is asked where it is read.
func (walk *visitedWalk) isNoPlaceOfList(made *shimast.Node, place valuePlace) bool {
	return place.isNamed() && place != lengthProperty &&
		walk.found.analyzer.isAlwaysList(walk.found.analyzer.checker.GetTypeAtLocation(made))
}

// ofMade follows a place of an object that the walk makes.
func (walk *visitedWalk) ofMade(made *shimast.Node, place valuePlace, path valuePath) bool {
	switch made.Kind {
	case shimast.KindObjectLiteralExpression:
		return walk.ofLiteral(made, place, path)
	case shimast.KindArrayLiteralExpression:
		return walk.isNoPlaceOfList(made, place) || place.isElement() && walk.ofElements(made, place, path)
	case shimast.KindNewExpression:
		return walk.ofConstruction(made, place, path)
	case shimast.KindCallExpression:
		return walk.isNoPlaceOfList(made, place) || place.isElement() && walk.ofMadeList(made, path)
	default:
		return false
	}
}

// ofLiteral follows the fields that a literal gives its object, and those that it copies.
func (walk *visitedWalk) ofLiteral(literal *shimast.Node, place valuePlace, path valuePath) bool {
	return allHold(literal.AsObjectLiteralExpression().Properties.Nodes, func(part *shimast.Node) bool {
		if part.Kind == shimast.KindSpreadAssignment {
			return walk.readsOld(part.Expression(), place, path)
		}

		if place == fieldNamePlace {
			return part.Name().Kind != shimast.KindComputedPropertyName || walk.isOld(part.Name().Expression())
		}

		return !place.canBeNamed(part.Name()) || walk.isStoredOld(assignedInLiteral(part), path)
	})
}

// canBeNamed reports whether a name in a literal can be the one of a place.
func (place valuePlace) canBeNamed(name *shimast.Node) bool {
	switch {
	case name.Kind == shimast.KindComputedPropertyName || place == everyFieldPlace:
		return true
	case place == elementPlace:
		return isNumberName(nameText(name))
	default:
		return nameText(name) == string(place)
	}
}

// ofElements follows the elements that a literal gives a list. Behind a spread their numbers are not
// known.
func (walk *visitedWalk) ofElements(literal *shimast.Node, place valuePlace, path valuePath) bool {
	elements := literal.Elements()

	if place != elementPlace {
		if written := writtenElement(literal, string(place)); written != nil {
			elements = []*shimast.Node{written}
		} else if !slices.ContainsFunc(elements, isSpread) {
			return true
		}
	}

	return allHold(elements, func(element *shimast.Node) bool {
		return element.Kind == shimast.KindOmittedExpression || walk.isStoredOld(element, path)
	})
}

// ofConstruction follows what a constructor gives its object. The fields of a class are places where the
// program stores something.
func (walk *visitedWalk) ofConstruction(made *shimast.Node, place valuePlace, path valuePath) bool {
	if class := walk.found.classNamed(made.Expression()); class != nil {
		return place.isNamed() && walk.found.makesNewObjects(class)
	}

	if !walk.makesCollection(made) {
		return false
	}

	return len(made.Arguments()) == settings.EmptyLength ||
		onlyArgument(made) != nil && walk.ofCollection(made, place, path)
}

// ofCollection is ofConstruction for a Set or a Map that is made from a list.
func (walk *visitedWalk) ofCollection(made *shimast.Node, place valuePlace, path valuePath) bool {
	source := onlyArgument(made)

	switch place {
	case elementPlace:
		return walk.found.makesSet(made) && walk.readsOld(source, elementPlace, path)
	case mapKeyPlace:
		return walk.readsPart(source, zeroText, path)
	case mapResultPlace:
		return walk.readsPart(source, oneText, path)
	default:
		return false
	}
}

// onlyArgument is the single argument of a call, or nil.
func onlyArgument(call *shimast.Node) *shimast.Node {
	arguments := call.Arguments()
	if len(arguments) != singleArgument || isSpread(arguments[settings.FirstArgument]) {
		return nil
	}

	return arguments[settings.FirstArgument]
}

// ofMadeList follows the elements of a list that a call of the library makes.
func (walk *visitedWalk) ofMadeList(made *shimast.Node, path valuePath) bool {
	found, callee := walk.found, skipOuter(made.Expression())
	object, only := callee.Expression(), onlyArgument(made)
	name, _ := found.analyzer.accessedName(callee)

	switch {
	case found.isLibraryObject(object, arrayTypeName):
		return only != nil && name == fromMethod && walk.readsOld(only, elementPlace, path)
	case found.isLibraryObject(object, objectTypeName):
		return only != nil && walk.ofFieldList(only, name, path)
	default:
		return found.isPlainArray(object) && walk.ofListMethod(made, name, path)
	}
}

// ofListMethod is ofMadeList for a method of a list.
func (walk *visitedWalk) ofListMethod(made *shimast.Node, name string, path valuePath) bool {
	object := skipOuter(made.Expression()).Expression()

	switch {
	case slices.Contains(listsOfParts(), name):
		return walk.readsOld(object, elementPlace, path)
	case name == concatMethod:
		return walk.readsOld(object, elementPlace, path) && allHold(made.Arguments(), func(added *shimast.Node) bool {
			return !isSpread(added) && walk.isPartOld(added, path)
		})
	default:
		only := onlyArgument(made)

		return only != nil && walk.ofMappedList(only, name, path)
	}
}

// ofFieldList is ofMadeList for Object.values and Object.keys.
func (walk *visitedWalk) ofFieldList(object *shimast.Node, name string, path valuePath) bool {
	return name == valuesMethod && !walk.found.analyzer.hasGetter() && walk.readsOld(object, everyFieldPlace, path) ||
		name == keysMethod && walk.readsOld(object, fieldNamePlace, path)
}

// ofMappedList is ofMadeList for map and flatMap: it follows what the callback gives back.
func (walk *visitedWalk) ofMappedList(callback *shimast.Node, name string, path valuePath) bool {
	holds, isKnown := map[string]func(value *shimast.Node) bool{
		mapMethod:     func(value *shimast.Node) bool { return walk.leadsToOld(value, path) },
		flatMapMethod: func(value *shimast.Node) bool { return walk.isPartOld(value, path) },
	}[name]

	function := walk.found.functionGiven(callback)

	return isKnown && function != nil && walk.found.givesResultsAtOnce(function) &&
		allHold(resultsIn(function), holds)
}

// isPartOld reports whether what concat or flatMap puts into its list was there before: the elements of
// a list, or the value itself.
func (walk *visitedWalk) isPartOld(value *shimast.Node, path valuePath) bool {
	analyzer := walk.found.analyzer
	current := analyzer.presentType(value)

	return current != nil && (!analyzer.mayHoldList(current) || walk.readsOld(value, elementPlace, path)) &&
		(analyzer.isAlwaysList(current) || walk.leadsToOld(value, path))
}

// hasGetter reports whether the program gives any member code of its own that a read runs.
func (analyzer *Analyzer) hasGetter() bool {
	for _, codes := range analyzer.accessorsByName() {
		if slices.ContainsFunc(codes, func(code memberCode) bool { return code.runs&readAccess != noAccess }) {
			return true
		}
	}

	return false
}
