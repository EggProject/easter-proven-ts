package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// listSearch follows the lists that are parts of an object through the program, and
// stops at the first place that does not only read them.
type listSearch struct {
	found   *structures
	symbols map[*shimast.Symbol]bool
	stopped *obstacle
	// names are the fields that can hold such a list.
	names   []string
	waiting []*shimast.Node
	// keepsSize says that the lists may not get a number or a text either: it closes no
	// cycle, but the list gets longer.
	keepsSize bool
}

func (found *structures) newListSearch(keepsSize bool, names ...string) *listSearch {
	return &listSearch{
		found: found, names: names, waiting: nil, symbols: map[*shimast.Symbol]bool{}, stopped: nil,
		keepsSize: keepsSize,
	}
}

func (search *listSearch) stop(node *shimast.Node, reason string) {
	if search.stopped == nil {
		search.stopped = &obstacle{node: node, reason: reason}
	}
}

func (search *listSearch) follow(places ...*shimast.Node) {
	search.waiting = append(search.waiting, places...)
}

// addName follows every value that is read from a field with this name.
func (search *listSearch) addName(name string) {
	if slices.Contains(search.names, name) {
		return
	}

	search.names = append(search.names, name)
	search.follow(search.found.partsIndex().reads[name]...)
}

// run follows the places until none is left.
func (search *listSearch) run() *obstacle {
	for len(search.waiting) > settings.EmptyLength && search.stopped == nil {
		place := search.waiting[settings.FirstElement]
		search.waiting = search.waiting[singleMember:]
		search.at(place)
	}

	return search.stopped
}

// at follows a place that reads a value which can be a list.
func (search *listSearch) at(place *shimast.Node) {
	checker := search.found.analyzer.checker

	switch {
	case place.Kind == shimast.KindBindingElement:
		if search.found.analyzer.mayHoldList(checker.GetTypeAtLocation(place)) {
			search.intoPattern(place.Name())
		}
	case place.Kind == shimast.KindPropertyAssignment || place.Kind == shimast.KindShorthandPropertyAssignment:
		if search.found.analyzer.mayHoldList(checker.GetTypeAtLocation(place.Name())) {
			search.stop(place, changesPartList)
		}
	case isWriteTarget(place):
	case search.found.analyzer.mayHoldList(checker.GetTypeAtLocation(place)):
		search.use(place)
	default:
	}
}

// intoPattern follows a list into the variable that gets it.
func (search *listSearch) intoPattern(name *shimast.Node) {
	switch name.Kind {
	case shimast.KindIdentifier:
		search.variable(name)
	case shimast.KindArrayBindingPattern:
		if search.holdsLists(name) {
			search.stop(name, changesPartList)
		}
	default:
		// A pattern for an object reads fields of the list, which hold no list.
	}
}

// variable follows every use of a variable that holds a list.
func (search *listSearch) variable(name *shimast.Node) {
	symbol := name.Symbol()
	if name.Parent != nil && name.Parent.Symbol() != nil {
		symbol = name.Parent.Symbol()
	}

	search.symbol(name, symbol)
}

func (search *listSearch) symbol(place *shimast.Node, symbol *shimast.Symbol) {
	if symbol == nil {
		search.stop(place, changesPartList)

		return
	}

	if search.symbols[symbol] {
		return
	}

	search.symbols[symbol] = true

	if search.found.changesOutside(symbol, nil) {
		search.stop(place, changedOutside)

		return
	}

	search.found.analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		if mention.Parent.Name() != mention || mention.Parent.Kind == shimast.KindShorthandPropertyAssignment {
			search.use(mention)
		}

		return search.stopped == nil
	})
}

// holdsLists reports whether the elements of a list can be lists.
func (search *listSearch) holdsLists(list *shimast.Node) bool {
	return search.found.analyzer.hasLists(search.found.analyzer.presentType(list))
}

// hasLists reports whether a type is no array, or one whose elements can be lists.
func (analyzer *Analyzer) hasLists(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.hasLists)
	default:
		return !analyzer.isArrayLike(current) ||
			slices.ContainsFunc(analyzer.typeArguments(current), analyzer.mayHoldList)
	}
}

// use judges one use of a list.
func (search *listSearch) use(list *shimast.Node) {
	list = withOuter(list)
	parent := list.Parent

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression:
		search.member(list, parent)
	case shimast.KindElementAccessExpression:
		search.element(list, parent)
	case shimast.KindForOfStatement, shimast.KindSpreadElement:
		if search.holdsLists(list) || isWriteTarget(list) {
			search.stop(list, changesPartList)
		}
	case shimast.KindBinaryExpression:
		search.operator(list, parent)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		search.argument(list, parent)
	default:
		search.other(list, parent)
	}
}

// element judges an access to an element of a list.
func (search *listSearch) element(list, access *shimast.Node) {
	if isWriteTarget(access) || callOf(access) != nil || search.holdsLists(list) {
		search.stop(access, changesPartList)
	}
}

// other judges the uses that give a list on or only look at it.
func (search *listSearch) other(list, parent *shimast.Node) {
	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		search.intoPattern(parent.Name())
	case shimast.KindReturnStatement, shimast.KindArrowFunction:
		search.result(list)
	case shimast.KindConditionalExpression:
		if parent.AsConditionalExpression().Condition != list {
			search.use(parent)
		}
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment, shimast.KindPropertyDeclaration:
		search.intoField(list, parent.Name())
	case shimast.KindIfStatement, shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindForStatement,
		shimast.KindPrefixUnaryExpression, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindTemplateSpan, shimast.KindVoidExpression, shimast.KindExportSpecifier, shimast.KindImportSpecifier:
	default:
		search.stop(list, changesPartList)
	}
}

// intoField follows a list into the field of a literal or of a class.
func (search *listSearch) intoField(list, name *shimast.Node) {
	if name.Kind == shimast.KindIdentifier || name.Kind == shimast.KindStringLiteral {
		search.addName(nameText(name))
	} else {
		search.stop(list, changesPartList)
	}
}

// member judges a method or a field of a list.
func (search *listSearch) member(list, access *shimast.Node) {
	name := access.Name().Text()
	call := listedCallOf(access)

	switch {
	case call == nil && callOf(access) != nil:
		search.stop(access, changesPartList)
	case isWriteTarget(access):
		if name != lengthProperty || search.keepsSize {
			search.stop(access, changesPartList)
		}
	case call != nil:
		search.method(list, call, name)
	case name != lengthProperty && slices.Contains(listMembers(), name):
		search.stop(access, changesPartList)
	default:
	}
}

// method judges the call of a method of a list.
func (search *listSearch) method(list, call *shimast.Node, name string) {
	if search.changedBy(list, call, name) {
		search.stop(call, changesPartList)
	} else if slices.Contains([]string{sortMethod, reverseMethod, copyWithinMethod, fillMethod}, name) {
		// These give the list itself.
		search.use(call)
	}
}

// changedBy reports whether a method puts something into a list, or gives a list that
// is an element of it or the list itself to code that is not followed.
func (search *listSearch) changedBy(list, call *shimast.Node, name string) bool {
	if slices.Contains(growingListMethods(), name) {
		return search.keepsSize || !search.found.analyzer.arePrimitive(call.Arguments())
	}

	return !slices.Contains(listMembers(), name) || search.holdsLists(list) || search.givesListOn(call)
}

// givesListOn reports whether a callback of a method gets the list itself, which stands
// behind the element and the index, and behind the result too in a call of reduce.
func (search *listSearch) givesListOn(call *shimast.Node) bool {
	method := accessedName(skipOuter(call.Expression())).Text()

	return search.found.analyzer.givesReceiver(call, method) &&
		slices.Contains(append(callbackMethods(), reduceMethod, reduceRightMethod), method) &&
		slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
			callback := skipOuter(argument)

			return isFunctionExpression(callback) || search.takesMore(callback, method)
		})
}

// takesMore reports whether a named function has more parameters than the element and the
// index, or is not known.
func (search *listSearch) takesMore(callback *shimast.Node, method string) bool {
	limit := elementAndIndex
	if method == reduceMethod || method == reduceRightMethod {
		limit++
	}

	analyzer := search.found.analyzer

	var function *shimast.Node
	if callback.Kind == shimast.KindIdentifier {
		function = analyzer.functionOfSymbol(analyzer.valueSymbol(callback))
	}

	if function == nil {
		return analyzer.typeMayBeCallable(analyzer.checker.GetTypeAtLocation(callback))
	}

	return len(function.Parameters()) > limit || getsAllArguments(function) || mentionsArguments(function)
}

// operator judges an operator that gets a list.
func (search *listSearch) operator(list, operation *shimast.Node) {
	expression := operation.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken, shimast.KindAmpersandAmpersandToken:
		search.use(operation)
	case shimast.KindCommaToken:
		if expression.Right == list {
			search.use(operation)
		}
	case shimast.KindEqualsToken, shimast.KindBarBarEqualsToken, shimast.KindQuestionQuestionEqualsToken,
		shimast.KindAmpersandAmpersandEqualsToken:
		if expression.Right == list {
			search.assigned(expression.Left)
			search.use(operation)
		}
	default:
		// A comparison or a calculation gives no list.
	}
}

// assigned follows a list into the place that an assignment writes.
func (search *listSearch) assigned(target *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		search.symbol(target, search.found.analyzer.valueSymbol(target))
	case shimast.KindPropertyAccessExpression:
		search.addName(target.Name().Text())
	default:
		search.stop(target, changesPartList)
	}
}

// argument follows a list into the functions that a call runs.
func (search *listSearch) argument(list, call *shimast.Node) {
	runs := search.found.edges.runsAt(call)

	if len(runs) == settings.EmptyLength || slices.ContainsFunc(runs, func(run codeRun) bool { return !run.direct }) {
		if !search.found.onlyReads(call) || search.holdsLists(list) {
			search.stop(call, changesPartList)
		}

		return
	}

	for _, run := range runs {
		search.intoParameter(call, search.found.parameterGiven(run.code, call, list))
	}
}

// intoParameter follows a list into the parameter that gets it, and into the field that the
// parameter of a constructor can declare.
func (search *listSearch) intoParameter(call, parameter *shimast.Node) {
	if parameter == nil {
		search.stop(call, changesPartList)

		return
	}

	search.intoPattern(parameter.Name())

	if parameter.ModifierFlags() != noFlags && parameter.Name().Kind == shimast.KindIdentifier {
		search.addName(parameter.Name().Text())
	}
}

// parameterGiven is the parameter that gets the argument at a position, or nil when it is not
// known.
func (found *structures) parameterGiven(code, call, list *shimast.Node) *shimast.Node {
	arguments, isKnown := found.analyzer.argumentsGiven(call)
	position := slices.Index(arguments, list)

	function := code
	if isClass(code) {
		function = constructorOf(code)
	}

	if function == nil || !isKnown || position < settings.FirstArgument ||
		spreadsBefore(arguments, position) {
		return nil
	}

	index := position + leadingThisParameters(function)
	if index >= len(function.Parameters()) ||
		function.Parameters()[index].AsParameterDeclaration().DotDotDotToken != nil || mentionsArguments(function) {
		return nil
	}

	return function.Parameters()[index]
}

// onlyReads reports whether a call of the library reads a list and gives nothing back
// that holds it.
func (found *structures) onlyReads(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || !found.analyzer.callsStandardLibrary(call) {
		return false
	}

	object, name := skipOuter(callee.Expression()), callee.Name().Text()
	if name == concatMethod {
		return found.isPlainArray(object)
	}

	return object.Kind == shimast.KindIdentifier && found.analyzer.isGlobalLibrary(object) &&
		readsWith(object.Text(), name, len(call.Arguments()) == singleArgument)
}

// readsWith is onlyReads for a function of an object of the library.
func readsWith(object, name string, isSingle bool) bool {
	switch object {
	case arrayTypeName:
		return name == isArrayMethod || name == fromMethod && isSingle
	case jsonObject:
		return name == stringifyMethod && isSingle
	case "console":
		return true
	case objectTypeName:
		return name == keysMethod || name == "isFrozen"
	default:
		return false
	}
}

// result follows a list that a function gives back into the calls of the function.
func (search *listSearch) result(list *shimast.Node) {
	function := outerFunction(list)
	if function == nil || !isCode(function) || function.Kind == shimast.KindConstructor || leavesStack(function) {
		search.stop(list, changesPartList)

		return
	}

	for _, run := range search.found.edges.callersOf(function) {
		switch {
		case run.direct:
			search.use(run.site)
		case search.found.callbackCall(run.site) != nil && !search.keepsResults(run.site):
		default:
			search.stop(run.site, changesPartList)
		}
	}
}

// keepsResults reports whether a method makes a list of what its callback gives.
func (*listSearch) keepsResults(call *shimast.Node) bool {
	method := accessedName(skipOuter(call.Expression())).Text()

	return method == mapMethod || method == flatMapMethod || method == reduceMethod || method == reduceRightMethod
}
