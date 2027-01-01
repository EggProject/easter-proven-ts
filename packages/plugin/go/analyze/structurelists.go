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
	// returned are the places in returns that were followed: a function can give back what it gets from
	// itself.
	returned map[*shimast.Node]bool
	// keepers are the variables of the lists that hold such a list as an element.
	keepers map[*shimast.Symbol]bool
	stopped *obstacle
	// names are the fields that can hold such a list.
	names   []string
	waiting []*shimast.Node
	// grown are the places that only put new objects into the lists, when takesNew says that these do not
	// stop the search.
	grown []*newPart
	// staysInPlace says that nothing else may get the list, whatever it does with it. An element
	// that is a list does not count.
	staysInPlace bool
	takesNew     bool
	// keepsSize says that the lists may not get a number or a text either: it closes no
	// cycle, but the list gets longer.
	keepsSize bool
}

func (found *structures) newListSearch(keepsSize bool, names ...string) *listSearch {
	return &listSearch{
		found: found, names: names, waiting: nil, symbols: map[*shimast.Symbol]bool{}, stopped: nil,
		returned: map[*shimast.Node]bool{},
		keepers:  map[*shimast.Symbol]bool{}, keepsSize: keepsSize, staysInPlace: false,
		grown: nil, takesNew: false,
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

// closesCycle is changesList for a list that may get new objects at any time.
func (found *structures) closesCycle(
	known *shimast.Symbol, places []*shimast.Node, names []string,
) *obstacle {
	search := found.newListSearch(false, slices.Clone(names)...)
	search.symbols[known], search.takesNew = true, true

	for _, place := range places {
		search.use(place)
	}

	if stopped := search.run(); stopped != nil {
		return stopped
	}

	return firstClosing(search.grown, names, search.names)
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
	case search.found.givesNewList(place):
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

// givesNewList reports whether a place gives a variable a new object, or a new list that no lists are in.
func (found *structures) givesNewList(place *shimast.Node) bool {
	return isRestOfObject(place) ||
		isRestOfList(place) && !found.analyzer.hasLists(found.analyzer.checker.GetTypeAtLocation(place))
}

// intoPattern follows a list into the variable that gets it.
func (search *listSearch) intoPattern(name *shimast.Node) {
	switch name.Kind {
	case shimast.KindIdentifier:
		search.variable(name)
	case shimast.KindArrayBindingPattern:
		for _, element := range name.AsBindingPattern().Elements.Nodes {
			if element.Name() != nil {
				search.follow(element)
			}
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
		search.handedOn(list, parent)
	}
}

// handedOn follows a list that other code gets without a call.
func (search *listSearch) handedOn(list, parent *shimast.Node) {
	switch parent.Kind {
	case shimast.KindArrayLiteralExpression:
		if call := search.found.appliedIn(parent); call != nil {
			search.argument(list, call)
		} else {
			search.held(list, parent)
		}
	case shimast.KindYieldExpression:
		search.yielded(list, parent)
	case shimast.KindJsxExpression:
		search.intoComponent(list, parent)
	default:
		search.stop(list, changesPartList)
	}
}

// appliedIn is the call that hands the elements of a list on as arguments, as in
// Reflect.apply(add, undefined, [1, 2]), or nil: no other code gets the list itself.
func (found *structures) appliedIn(arguments *shimast.Node) *shimast.Node {
	call := withOuter(arguments).Parent
	if call.Kind != shimast.KindCallExpression || skipOuter(call.Expression()) == arguments ||
		found.analyzer.functionHandedOn(call) == nil {
		return nil
	}

	return call
}

// held follows a list that is an element of another one.
func (search *listSearch) held(list, holder *shimast.Node) {
	if search.staysInPlace || isWriteTarget(list) {
		search.stop(list, changesPartList)
	} else {
		search.use(holder)
	}
}

// yielded judges yield*, which gives the elements, and yield, which gives the list itself.
func (search *listSearch) yielded(list, yield *shimast.Node) {
	if yield.AsYieldExpression().AsteriskToken == nil || search.holdsLists(list) {
		search.stop(list, changesPartList)
	}
}

// intoComponent follows a list into an attribute of a component of the program, which reads it by
// the name of the attribute (https://react.dev/learn/passing-props-to-a-component).
func (search *listSearch) intoComponent(list, expression *shimast.Node) {
	attribute := expression.Parent
	if attribute.Kind != shimast.KindJsxAttribute || attribute.Name().Kind != shimast.KindIdentifier {
		search.stop(list, changesPartList)

		return
	}

	tag := attribute.Parent.Parent.TagName()
	if component := search.found.functionGiven(tag); component == tag ||
		component == nil && search.found.endingClassNamed(tag) == nil {
		search.stop(list, changesPartList)

		return
	}

	search.intoField(list, attribute.Name())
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
	case search.changedBy(call, name) && !search.getsNew(call, name):
		search.stop(call, changesPartList)
	case slices.Contains([]string{sortMethod, reverseMethod, copyWithinMethod, fillMethod}, name):
		// These give the list itself.
		search.use(call)
	default:
		if search.givesListOn(call) {
			search.intoLastParameter(call, name)
		}

		search.inner(list, func() { search.innerBy(call, name) })
	}
}

// getsNew notes a method that puts only new objects, or the parts of a walk, into a list, when the search
// takes them.
func (search *listSearch) getsNew(call *shimast.Node, name string) bool {
	if !search.takesNew || !slices.Contains([]string{pushMethod, unshiftMethod, spliceMethod}, name) {
		return false
	}

	part := search.found.newPartOf(call)
	if part == nil {
		part = search.found.lowerPartOf(call)
	}

	if part != nil {
		search.grown = append(search.grown, part)
	}

	return part != nil
}

// changedBy reports whether a method puts something into a list, or gives the list itself to code
// that is not followed.
func (search *listSearch) changedBy(call *shimast.Node, name string) bool {
	if slices.Contains(growingListMethods(), name) {
		return search.keepsSize || !search.found.arePlain(call.Arguments()...)
	}

	return !slices.Contains(listMembers(), name)
}

// intoLastParameter follows a list into the callback of its method, whose last parameter gets the
// list itself.
func (search *listSearch) intoLastParameter(call *shimast.Node, method string) {
	callback := search.found.functionGiven(call.Arguments()[settings.FirstArgument])
	if callback == nil || !shimast.IsFunctionLike(callback) ||
		getsAllArguments(callback) || mentionsArguments(callback) {
		search.stop(call, changesPartList)

		return
	}

	position := elementAndIndex
	if isReducing(method) {
		position++
	}

	if parameter := parameterAt(parametersOf(callback), position); parameter != nil {
		search.intoParameter(call, parameter)
	}
}

// innerBy follows the elements that a method gives to a callback, or gives back alone or in a new
// list.
func (search *listSearch) innerBy(call *shimast.Node, name string) {
	given := search.found.callbackCall(call)
	isPart := slices.Contains(slices.Concat(listsOfParts(), partsOfLists()), name)

	switch {
	case given != nil:
		search.intoCallback(call, given)
	case name == pushMethod || name == unshiftMethod:
		// They give back the length of the list and none of its elements
		// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.push).
	case name == flatMethod && len(call.Arguments()) == settings.EmptyLength:
		// The new list has the elements of the lists in this one.
		search.inner(call, func() { search.use(call) })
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
	callback := search.found.functionGiven(given.callback)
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
	if isReducing(method) {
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
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		search.use(operation)
	case shimast.KindCommaToken, shimast.KindAmpersandAmpersandToken:
		// && gives its left side only when this is no object
		// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-binary-logical-operators).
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
	if search.found.analyzer.bindsForCall(call) {
		call = withOuter(call).Parent
	}

	if handed := search.found.handedIn(call); handed != nil && !handed.isList && search.isHandedOn(list, handed) {
		// Object.freeze(list) gives the list itself.
		search.use(call)

		return
	}

	if outer := search.found.keptIn(list, call); outer != nil {
		search.keeper(call, outer)

		return
	}

	if holder := search.found.mapWith(call); holder != nil {
		search.intoMap(holder)

		return
	}

	runs := search.found.edges.runsAt(call)
	if !areKnown(runs) {
		search.intoLibrary(list, call)

		return
	}

	for _, run := range runs {
		search.intoParameter(call, search.found.analyzer.parameterGiven(call, run.code, list))
	}
}

// intoLibrary judges a list that code outside of the program gets. What Object.values gives is
// followed at every place (partIndex.lists).
func (search *listSearch) intoLibrary(list, call *shimast.Node) {
	if !search.found.onlyReads(list, call) || search.holdsLists(list) && !readsUnnamedIn(call) {
		search.stop(call, changesPartList)
	}
}

// isHandedOn reports whether a call gives back the value of an argument.
func (*listSearch) isHandedOn(argument *shimast.Node, handed *handedParts) bool {
	return slices.ContainsFunc(handed.all, func(part handedPart) bool {
		return part.kind == handsValue && skipOuter(part.value) == skipOuter(argument)
	})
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
func (found *structures) onlyReads(list, call *shimast.Node) bool {
	switch {
	case call.Kind == shimast.KindNewExpression:
		return found.makesSet(call)
	case call.Kind != shimast.KindCallExpression:
		return false
	default:
	}

	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	object, name := skipOuter(callee.Expression()), callee.Name().Text()
	if found.isConsole(object) {
		return true
	}

	if !found.analyzer.callsStandardLibrary(call) {
		return false
	}

	if name == concatMethod {
		return found.isPlainArray(object)
	}

	return object.Kind == shimast.KindIdentifier && found.analyzer.isGlobalLibrary(object) &&
		found.readsWith(object.Text(), name, list, call)
}

// isConsole reports whether an expression names the console, which only writes what it gets. The types of
// Node.js declare it a second time.
func (found *structures) isConsole(object *shimast.Node) bool {
	symbol := found.analyzer.valueSymbol(object)

	return accessedNameIsOf(object, "console") && symbol != nil && len(symbol.Declarations()) > settings.EmptyLength &&
		isPlatformSymbol(symbol)
}

// readsWith is onlyReads for a function of an object of the library.
func (found *structures) readsWith(object, name string, list, call *shimast.Node) bool {
	switch object {
	case arrayTypeName:
		return name == isArrayMethod || name == fromMethod &&
			withOuter(call.Arguments()[settings.FirstArgument]) == withOuter(list)
	case jsonObject:
		return name == stringifyMethod && found.readsWithoutFunction(call)
	case objectTypeName:
		return slices.Contains([]string{keysMethod, valuesMethod, entriesMethod, "isFrozen"}, name)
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

	if search.returned[list] {
		return
	}

	search.returned[list] = true

	for _, run := range search.found.edges.callersOf(function) {
		switch {
		case run.direct:
			search.use(run.site)
		case search.isAccumulated(run.site, function):
			search.intoParameter(run.site, parameterAt(parametersOf(function), settings.FirstArgument))
			search.use(run.site)
		case search.found.callbackCall(run.site) == nil || search.keepsResult(run.site, list):
			search.stop(run.site, changesPartList)
		default:
		}
	}
}

// isAccumulated reports whether a function is the callback of reduce: its result is the first argument of
// its next run, or what the method gives
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.reduce).
func (search *listSearch) isAccumulated(call, function *shimast.Node) bool {
	given := search.found.callbackCall(call)

	return given != nil && given.position == settings.SecondArgument &&
		skipOuter(given.callback) == function && !getsAllArguments(function) && !mentionsArguments(function)
}

// givesBackAtOnce reports whether a return of some code gives its value to the calls of the code.
func givesBackAtOnce(function *shimast.Node) bool {
	return function != nil && isCode(function) && function.Kind != shimast.KindConstructor && !leavesStack(function)
}

// keepsResult reports whether a method makes a value that holds the list which its callback gives.
// flatMap puts the elements of the list into a new one.
func (search *listSearch) keepsResult(call, list *shimast.Node) bool {
	switch accessedName(skipOuter(call.Expression())).Text() {
	case flatMapMethod:
		return search.holdsLists(list)
	case mapMethod, reduceMethod, reduceRightMethod, fromMethod:
		return true
	default:
		return false
	}
}
