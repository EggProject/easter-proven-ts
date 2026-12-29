package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// argumentsGiven are the expressions whose values a call gives to the parameters of the
// function that it runs, by their position: those behind the value of this for call and bind,
// the elements of a written list for apply and Reflect.apply, and the values of a tagged
// template, whose first argument, the texts, is nil. It reports false where the places of the
// values are not written in the call.
func (analyzer *Analyzer) argumentsGiven(call *shimast.Node) ([]*shimast.Node, bool) {
	if call.Kind == shimast.KindTaggedTemplateExpression {
		return argumentsOf(call), true
	}

	if call.Kind != shimast.KindCallExpression && call.Kind != shimast.KindNewExpression {
		return nil, false
	}

	callee := skipOuter(call.Expression())

	switch {
	case callee.Kind == shimast.KindCallExpression:
		return analyzer.argumentsOfResult(call, callee)
	case call.Kind == shimast.KindNewExpression || !isMemberAccess(callee):
		return call.Arguments(), true
	default:
		return analyzer.argumentsOfMethod(call, callee)
	}
}

// argumentsOfMethod is argumentsGiven for a call of a member.
func (analyzer *Analyzer) argumentsOfMethod(call, callee *shimast.Node) ([]*shimast.Node, bool) {
	switch {
	case callee.Kind == shimast.KindPropertyAccessExpression && analyzer.reflects(callee):
		return argumentsInList(call, listOfApply)
	case analyzer.runsPlainly(call, callMethod):
		return behindThis(call.Arguments())
	case analyzer.runsPlainly(call, applyMethod):
		return argumentsInList(call, singleArgument)
	default:
		return call.Arguments(), !analyzer.mayRunReceiver(call, callee, callMethod, applyMethod, bindMethod)
	}
}

// argumentsOfResult is argumentsGiven for a call of what another call gives. A function that is
// bound has arguments of its own.
func (analyzer *Analyzer) argumentsOfResult(call, made *shimast.Node) ([]*shimast.Node, bool) {
	if analyzer.runsPlainly(made, bindMethod) {
		return analyzer.argumentsBound(made, call)
	}

	callee := skipOuter(made.Expression())

	return call.Arguments(), !isMemberAccess(callee) || !analyzer.mayRunReceiver(made, callee, bindMethod)
}

// mayRunReceiver reports whether a call of a member can be one of the methods that hand the
// arguments on to the function in front of them: it has the name of one, or a name that is not
// known, and no code of the project declares it. The first argument is the value of this there
// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-function.prototype.call).
func (analyzer *Analyzer) mayRunReceiver(call, callee *shimast.Node, methods ...string) bool {
	name := accessedName(callee)
	if name != nil && !slices.Contains(methods, name.Text()) {
		return false
	}

	signature := analyzer.checker.GetResolvedSignature(call)

	return signature == nil || signature.Declaration() == nil || isPlatformFile(sourceFileOf(signature.Declaration()))
}

// runsPlainly reports whether a call is one of a method that every function has from the
// platform, and nothing in the program gives a member with this name another value.
func (analyzer *Analyzer) runsPlainly(call *shimast.Node, method string) bool {
	callee := skipOuter(call.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression && callee.Name().Text() == method &&
		!analyzer.isReplaced(method) && !analyzer.isMethodReplaced(method) &&
		!analyzer.declaresMember(method) && analyzer.callsPlatform(call)
}

// declaresMember reports whether the program declares a member with a name in an object or in a
// class. Object.assign and Object.setPrototypeOf can give it to a function.
func (analyzer *Analyzer) declaresMember(name string) bool {
	known, isKnown := analyzer.declaredMembers[name]
	if isKnown {
		return known
	}

	declares := slices.ContainsFunc(analyzer.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return analyzer.isProjectFile(file) && !file.IsDeclarationFile &&
			hasPart(file.AsNode(), func(node *shimast.Node) bool { return analyzer.declaresAs(node, name) })
	})
	analyzer.declaredMembers[name] = declares

	return declares
}

// declaresAs reports whether a node declares a member that can have a name. A calculated name
// can be every name, when the member can be a function.
func (analyzer *Analyzer) declaresAs(node *shimast.Node, name string) bool {
	switch node.Kind {
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment, shimast.KindPropertyDeclaration,
		shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
	default:
		return false
	}

	if node.Name().Kind != shimast.KindComputedPropertyName {
		return nameText(node.Name()) == name
	}

	key := skipOuter(node.Name().Expression())
	if key.Kind == shimast.KindStringLiteral || key.Kind == shimast.KindNoSubstitutionTemplateLiteral {
		return key.Text() == name
	}

	return node.Kind != shimast.KindPropertyAssignment ||
		analyzer.canTypeBeCalled(analyzer.checker.GetTypeAtLocation(node.Initializer()))
}

// reflects reports whether a callee is Reflect.apply of the platform.
func (analyzer *Analyzer) reflects(callee *shimast.Node) bool {
	object := skipOuter(callee.Expression())

	return callee.Name().Text() == applyMethod && object.Kind == shimast.KindIdentifier &&
		object.Text() == reflectObject && analyzer.isGlobalLibrary(object)
}

// behindThis are the arguments of call or bind without the value of this.
func behindThis(arguments []*shimast.Node) ([]*shimast.Node, bool) {
	if len(arguments) == settings.EmptyLength {
		return nil, true
	}

	return arguments[singleArgument:], !isSpread(arguments[settings.FirstArgument])
}

// argumentsInList are the elements of the list that stands at a position of a call.
func argumentsInList(call *shimast.Node, position int) ([]*shimast.Node, bool) {
	arguments := call.Arguments()
	if slices.ContainsFunc(arguments, isSpread) {
		return nil, false
	}

	if len(arguments) <= position {
		return nil, true
	}

	list := skipOuter(arguments[position])
	if list.Kind != shimast.KindArrayLiteralExpression {
		return nil, false
	}

	elements := list.AsArrayLiteralExpression().Elements.Nodes

	return elements, !slices.ContainsFunc(elements, func(element *shimast.Node) bool {
		return isSpread(element) || element.Kind == shimast.KindOmittedExpression
	})
}

// argumentsBound are the arguments of a call of what bind gives in the same expression:
// those of bind stand in front of those of the call. The name in front of bind has to stand
// for one function, because a function that is bound already has arguments of its own.
func (analyzer *Analyzer) argumentsBound(bind, call *shimast.Node) ([]*shimast.Node, bool) {
	if analyzer.functionBound(call) == nil {
		return nil, false
	}

	bound, isKnown := behindThis(bind.Arguments())

	return slices.Concat(bound, call.Arguments()), isKnown
}

// functionBound is the function that a call such as walk.bind(undefined, tree)() runs, or nil.
func (analyzer *Analyzer) functionBound(call *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	bind := skipOuter(call.Expression())
	if bind.Kind != shimast.KindCallExpression || !analyzer.runsPlainly(bind, bindMethod) {
		return nil
	}

	symbol := analyzer.variableOf(skipOuter(skipOuter(bind.Expression()).Expression()))
	if symbol == nil {
		return nil
	}

	return analyzer.functionOfSymbol(symbol)
}

// givesByPosition reports whether a call gives its arguments to the parameters of a code by
// their position. The elements of a spread argument have no position, but all of them go into
// a rest parameter that begins there or in front of it.
func (analyzer *Analyzer) givesByPosition(call, code *shimast.Node) bool {
	arguments, isKnown := analyzer.argumentsGiven(call)
	if !isKnown {
		return false
	}

	spread := slices.IndexFunc(arguments, func(argument *shimast.Node) bool {
		return argument != nil && isSpread(argument)
	})
	rest := restPosition(code)

	return spread == noPosition || rest != noPosition && rest <= spread
}

// valueGiven is the expression whose value a parameter has while the function that a call runs
// works: the argument of the call, or the default of the parameter when the call gives none. The
// function of the parameter has to be the one that the call runs itself, not one that a function
// of the library calls back.
//
// The expression is nil when the parameter is undefined. False means that the value is not known:
// call, apply or bind hide the arguments, a list is spread in front of the parameter or at it, the
// parameter collects the rest or is this, its function assigns it, it gets the texts of a tagged
// template, or it has a default and the argument can be undefined.
func (analyzer *Analyzer) valueGiven(call, parameter *shimast.Node) (*shimast.Node, bool) {
	arguments, isKnown := analyzer.argumentsGiven(call)
	position := slices.Index(parametersOf(parameter.Parent), parameter)

	if !isKnown || position == noPosition || isRestParameter(parameter) || spreadsBefore(arguments, position) ||
		analyzer.assignsParameter(parameter) {
		return nil, false
	}

	if position >= len(arguments) {
		return parameter.Initializer(), true
	}

	argument := arguments[position]
	if argument == nil || parameter.Initializer() != nil && !analyzer.isPresent(argument) {
		return nil, false
	}

	return argument, true
}

// assignsParameter reports whether a function assigns one of its parameters. The parts of a
// pattern are variables of their own.
func (analyzer *Analyzer) assignsParameter(parameter *shimast.Node) bool {
	return parameter.Name().Kind == shimast.KindIdentifier &&
		analyzer.assignedAnywhere(parameter.Parent)[parameter.Name().Text()]
}

// isPresent reports whether the value of an expression is known not to be undefined.
func (analyzer *Analyzer) isPresent(expression *shimast.Node) bool {
	made := skipOuter(expression)

	switch made.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindArrowFunction,
		shimast.KindFunctionExpression, shimast.KindClassExpression, shimast.KindStringLiteral,
		shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTemplateExpression, shimast.KindNumericLiteral,
		shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindTrueKeyword,
		shimast.KindFalseKeyword, shimast.KindNullKeyword:
		return true
	case shimast.KindBinaryExpression:
		if calculates(made.AsBinaryExpression().OperatorToken.Kind) {
			return true
		}
	default:
	}

	return !analyzer.trustOf(expression).absent &&
		analyzer.constituentsOf(analyzer.checker.GetTypeAtLocation(made)) != nil
}

// calculates reports whether an operator makes a value of its own, and gives none of its sides.
func calculates(operator shimast.Kind) bool {
	return operator != shimast.KindCommaToken && operator != shimast.KindEqualsToken && !skipsRightSide(operator)
}

// parameterGiven is the parameter of a code, a function or a class, that gets an argument which is
// written in a call of it. It is nil when that is not known: call, apply or bind hide the
// arguments, a list is spread in front of the argument or is the argument, a rest parameter or no
// parameter gets it, or the code reads its arguments through the object with this name.
func (analyzer *Analyzer) parameterGiven(call, code, argument *shimast.Node) *shimast.Node {
	arguments, isKnown := analyzer.argumentsGiven(call)
	position := slices.Index(arguments, argument)

	if !isKnown || position == noPosition || spreadsBefore(arguments, position) || mentionsArguments(code) {
		return nil
	}

	parameter := parameterAt(parametersOf(code), position)
	if parameter == nil || isRestParameter(parameter) {
		return nil
	}

	return parameter
}

// restPosition is the position of the rest parameter of a code, or -1.
func restPosition(code *shimast.Node) int {
	function := code
	if isClass(code) {
		function = constructorOf(code)
	}

	if function == nil {
		return noPosition
	}

	return slices.IndexFunc(function.Parameters()[leadingThisParameters(function):], isRestParameter)
}

// sizedArguments are the values that a call gives, with their sizes, in the order of
// argumentsGiven. The values of the written arguments are known, and those that bind got.
func (prover *prover) sizedArguments(call *shimast.Node, arguments []value) []sizedValue {
	given, _ := prover.analyzer.argumentsGiven(call)
	known := maps.Clone(prover.noted.boundValues)

	for index, argument := range argumentsOf(call) {
		if argument != nil {
			known[argument] = arguments[index]
			addWrittenElements(known, skipOuter(argument), arguments[index])
		}
	}

	sizes := make([]sizedValue, settings.EmptyLength, len(given))

	for _, argument := range given {
		sizes = append(sizes, prover.sizeAmong(known, argument))
	}

	return sizes
}

// sizeAmong is the size of an argument whose value can be among the known ones. The texts of a
// tagged template are nil.
func (prover *prover) sizeAmong(known map[*shimast.Node]value, argument *shimast.Node) sizedValue {
	if spread, isNoted := prover.noted.spreadSizes[argument]; isNoted {
		return spread
	}

	current, isKnown := known[argument]
	if argument == nil || !isKnown {
		return prover.sized(unknownValue())
	}

	return prover.sizedArgument(argument, current)
}

// addWrittenElements adds the values of the elements of a written list.
func addWrittenElements(known map[*shimast.Node]value, list *shimast.Node, listed value) {
	if list.Kind != shimast.KindArrayLiteralExpression || listed.array == nil {
		return
	}

	elements, parts := list.AsArrayLiteralExpression().Elements.Nodes, listed.array.snapshot.parts
	if len(elements) != len(parts) {
		return
	}

	for position, element := range elements {
		known[element] = parts[position].value
	}
}

// noteBound keeps the values that bind gets, for the call of the function that it gives.
func (prover *prover) noteBound(call *shimast.Node, arguments []value) {
	outer := withOuter(call).Parent
	if !prover.isRecursive() || outer == nil || outer.Kind != shimast.KindCallExpression ||
		skipOuter(outer.Expression()) != call || prover.analyzer.functionBound(outer) == nil {
		return
	}

	for index, argument := range call.Arguments() {
		prover.noted.boundValues[argument] = arguments[index]
	}
}

// noteSpread keeps the length that a list has when a call spreads it. Only a list with the
// iterator of the library gives as many elements as its length says.
func (prover *prover) noteSpread(spread *shimast.Node, list value) {
	if !prover.isRecursive() {
		return
	}

	size := prover.sized(unknownValue())
	size.isSpread = true

	if prover.analyzer.structures.isPlainArray(spread.Expression()) {
		sized := prover.sizedArgument(spread.Expression(), list)
		size.length, size.isMade = sized.length, sized.isMade
	}

	prover.noted.spreadSizes[spread] = size
}

// given is what a call gives to the parameter at a position of a code: its rest parameter
// gets a new list of all arguments from its position on.
func (call *recordedCall) given(code *shimast.Node, position int) *sizedValue {
	if position != restPosition(code) {
		if position >= len(call.arguments) {
			return nil
		}

		return &call.arguments[position]
	}

	return argumentList(call.arguments[min(position, len(call.arguments)):])
}

// argumentList is a new list of some arguments, where a spread list counts with its length.
func argumentList(arguments []sizedValue) *sizedValue {
	list := sizedValue{value: unknownValue(), length: unknownValue().term, isMade: true, isSpread: false}
	single := settings.EmptyLength

	var lengths []smt.Term

	for index := range arguments {
		argument := &arguments[index]

		switch {
		case !argument.isSpread:
			single++
		case argument.length.Text == "":
			return &list
		default:
			lengths = append(lengths, argument.length)
			list.isMade = list.isMade && argument.isMade
		}
	}

	if single > settings.EmptyLength || len(lengths) == settings.EmptyLength {
		lengths = append(lengths, smt.Number(float64(single)))
	}

	list.length = lengths[settings.FirstElement]
	for _, length := range lengths[singleArgument:] {
		list.length = smt.Arithmetic("+", list.length, length)
	}

	return &list
}
