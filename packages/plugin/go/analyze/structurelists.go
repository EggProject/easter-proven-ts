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
	// staysInPlace says that nothing else may get the list, whatever it does with it. An element
	// that is a list does not count.
	staysInPlace bool
	// keepsSize says that the lists may not get a number or a text either: it closes no
	// cycle, but the list gets longer.
	keepsSize bool
}

func (found *structures) newListSearch(keepsSize bool, names ...string) *listSearch {
	return &listSearch{
		found: found, names: names, waiting: nil, symbols: map[*shimast.Symbol]bool{}, stopped: nil,
		keepsSize: keepsSize, staysInPlace: false,
	}
}

// changesList is the first place that changes a list which some places of the program use, or nil.
// The list can be the value of a variable whose other uses need no search.
func (found *structures) changesList(
	known *shimast.Symbol, places []*shimast.Node, keepsSize bool, names []string,
) *obstacle {
	search := found.newListSearch(keepsSize, slices.Clone(names)...)
	search.symbols[known] = true

	for _, place := range places {
		search.use(place)
	}

	return search.run()
}

// onlyLooksAt reports whether a use of a list reads the list in place, and gives it to nothing
// else.
func (found *structures) onlyLooksAt(place *shimast.Node) bool {
	search := found.newListSearch(true)
	search.staysInPlace = true
	search.use(place)

	return search.stopped == nil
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
	if search.staysInPlace {
		search.stop(nil, changesPartList)
	}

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
	if symbol == nil || search.staysInPlace {
		search.stop(place, changesPartList)

		return
	}

	if !search.symbols[symbol] {
		search.symbols[symbol] = true
		search.useAll(place, symbol)
	}
}

// useAll follows a list to every place that names its variable.
func (search *listSearch) useAll(place *shimast.Node, symbol *shimast.Symbol) {
	if outerFunction(symbol.ValueDeclaration()) == nil && search.found.changesModule(place, symbol, nil) {
		search.stop(place, changedOutside)

		return
	}

	places, isKnown := search.found.analyzer.placesNaming(symbol)
	if !isKnown {
		search.stop(place, changesPartList)
	}

	for _, mention := range places {
		if mention.Parent.Name() != mention || mention.Parent.Kind == shimast.KindShorthandPropertyAssignment {
			search.use(mention)
		}
	}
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
	if search.stopped != nil {
		return
	}

	list = withOuter(list)
	parent := list.Parent

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression:
		search.member(list, parent)
	case shimast.KindElementAccessExpression:
		search.element(list, parent)
	case shimast.KindForOfStatement:
		search.walked(list, parent)
	case shimast.KindSpreadElement:
		search.spread(list, parent)
	case shimast.KindBinaryExpression:
		search.operator(list, parent)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		search.argument(list, parent)
	default:
		search.other(list, parent)
	}
}

// element judges an access to an element of a list, and follows an element that is a list.
func (search *listSearch) element(list, access *shimast.Node) {
	switch {
	case isWriteTarget(access) || callOf(access) != nil:
		search.stop(access, changesPartList)
	default:
		search.inner(list, func() { search.use(access) })
	}
}

// inner follows the elements of a list when they can be lists.
func (search *listSearch) inner(list *shimast.Node, follow func()) {
	if !search.staysInPlace && search.holdsLists(list) {
		follow()
	}
}

// spread judges a list whose elements go into another one.
func (search *listSearch) spread(list, spread *shimast.Node) {
	if isWriteTarget(list) {
		search.stop(list, changesPartList)
	}

	search.inner(list, func() {
		if spread.Parent.Kind == shimast.KindArrayLiteralExpression {
			search.use(spread.Parent)
		} else {
			search.stop(list, changesPartList)
		}
	})
}

// walked judges a loop over a list, and follows the elements that are lists.
func (search *listSearch) walked(list, loop *shimast.Node) {
	if isWriteTarget(list) {
		search.stop(list, changesPartList)
	}

	search.inner(list, func() {
		if first := loop.Initializer(); first.Kind == shimast.KindVariableDeclarationList {
			search.intoPattern(first.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name())
		} else {
			search.assigned(first)
		}
	})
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
	case shimast.KindTemplateSpan:
		// A template without a tag makes a text of the list.
		if tagged := parent.Parent.Parent; tagged.Kind == shimast.KindTaggedTemplateExpression {
			search.argument(list, tagged)
		}
	case shimast.KindIfStatement, shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindForStatement,
		shimast.KindPrefixUnaryExpression, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindVoidExpression, shimast.KindExportSpecifier, shimast.KindImportSpecifier:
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
	switch {
	case search.changedBy(call, name):
		search.stop(call, changesPartList)
	case slices.Contains([]string{sortMethod, reverseMethod, copyWithinMethod, fillMethod}, name):
		// These give the list itself.
		search.use(call)
	default:
		search.inner(list, func() { search.innerBy(call, name) })
	}
}

// changedBy reports whether a method puts something into a list, or gives the list itself to code
// that is not followed.
func (search *listSearch) changedBy(call *shimast.Node, name string) bool {
	if slices.Contains(growingListMethods(), name) {
		return search.keepsSize || !search.found.arePlain(call.Arguments()...)
	}

	return !slices.Contains(listMembers(), name) || search.givesListOn(call)
}

// innerBy follows the elements that a method gives to a callback, or gives back alone or in a new
// list.
func (search *listSearch) innerBy(call *shimast.Node, name string) {
	given := search.found.callbackCall(call)
	isPart := slices.Contains(slices.Concat(listsOfParts(), partsOfLists()), name)

	switch {
	case given != nil:
		search.intoCallback(call, given)
	case !isPart || slices.Contains(callbackMethods(), name):
		search.stop(call, changesPartList)

		return
	default:
	}

	if isPart {
		search.use(call)
	}
}

// intoCallback follows an element into the parameter of a callback.
func (search *listSearch) intoCallback(call *shimast.Node, given *callbackCall) {
	callback := skipOuter(given.callback)
	if callback.Kind == shimast.KindIdentifier {
		callback = search.found.analyzer.functionOfSymbol(search.found.analyzer.valueSymbol(callback))
	}

	if callback == nil || !isFunctionExpression(callback) && callback.Kind != shimast.KindFunctionDeclaration ||
		getsAllArguments(callback) || mentionsArguments(callback) {
		search.stop(call, changesPartList)

		return
	}

	if parameter := parameterAt(parametersOf(callback), given.position); parameter != nil {
		search.intoParameter(call, parameter)
	}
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

	return len(parametersOf(function)) > limit || getsAllArguments(function) || mentionsArguments(function)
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
		search.intoParameter(call, search.found.analyzer.parameterGiven(call, run.code, list))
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

// onlyReads reports whether a call of the library reads a list and gives nothing back
// that holds it.
func (found *structures) onlyReads(call *shimast.Node) bool {
	if call.Kind == shimast.KindTaggedTemplateExpression {
		return false
	}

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
	if search.staysInPlace || !givesBackAtOnce(function) {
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

// givesBackAtOnce reports whether a return of some code gives its value to the calls of the code.
func givesBackAtOnce(function *shimast.Node) bool {
	return function != nil && isCode(function) && function.Kind != shimast.KindConstructor && !leavesStack(function)
}

// keepsResults reports whether a method makes a list of what its callback gives.
func (*listSearch) keepsResults(call *shimast.Node) bool {
	method := accessedName(skipOuter(call.Expression())).Text()

	return method == mapMethod || method == flatMapMethod || method == reduceMethod || method == reduceRightMethod
}
