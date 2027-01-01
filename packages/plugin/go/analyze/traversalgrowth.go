package analyze

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// growthSearch looks for an element that the code of a traversal can add to the
// array, the Set or the Map that is read. Only additions count: an element that
// is taken away and added again is read again, so a deletion lowers no limit
// (ECMAScript, Set.prototype.forEach: "a value will be revisited if it is
// deleted after it has been visited and then re-added").
//
// Unless one variable of the function holds the value alone, all code that the
// search does not see counts as an addition: a call of a value, a call or a write
// on an object from outside, and a function of the library that can run such code.
type growthSearch struct {
	analyzer *Analyzer
	// whole is the statement or the expression that holds the traversal.
	whole *shimast.Node
	// held is the expression of the value that is read, and root what it starts
	// with.
	held *shimast.Node
	// open is the first call of a function that code outside of the program gives. What it adds is
	// counted while the traversal runs.
	open *shimast.Node
	// added is the first code that can add an element, and repeated the first one
	// that adds the element that is read again.
	added    *shimast.Node
	repeated *shimast.Node
	// present are the variables that hold the key of the element that is read: to
	// add it again changes nothing while nothing is taken away.
	present map[*shimast.Symbol]bool
	// lent are the arguments that the parameters of the called functions stand for.
	lent map[*shimast.Symbol]*shimast.Node
	// laterValues are the parameters that stand for a value of a later call of the function around the
	// traversal (isOfLaterCall), and isLaterCall says that the search is in the code of such a call.
	laterValues map[*shimast.Symbol]bool
	// functions are the arguments with which the code of a function was searched, and hidden the
	// same for code of a value (inHidden). isHidden says that the search is there. running are the
	// functions in whose code it is.
	functions map[*shimast.Node][][]contextArgument
	hidden    map[*shimast.Node][][]contextArgument
	running   map[*shimast.Node]bool
	root      holderRoot
	// context is the number of the call whose code is searched, and contexts how many were.
	context  int
	contexts int
	// longest is the largest length that the writes to elements at written numbers give the
	// list, or zero without such a write.
	longest     int
	isHidden    bool
	isLaterCall bool
	// isAlone says that a variable of the function around the traversal is the only
	// holder of the value.
	isAlone bool
	// searchedValues says that the functions that unknown code can run were searched.
	searchedValues bool
	removes        bool
}

// origin says where the value of a variable comes from, and so who else can hold
// it. Whether a caller gives the same value twice is not asked: a parameter can be
// every value from outside of the function.
type origin int

const (
	// unknownOrigin is a value that other code can hold.
	unknownOrigin origin = iota
	// newOrigin is a value that the function around the traversal makes.
	newOrigin
	parameterOrigin
	// moduleOrigin is a value that every function of the module can name.
	moduleOrigin
)

// holderRoot is the variable that an expression such as order.items starts with.
type holderRoot struct {
	symbol *shimast.Symbol
	origin origin
	// isPath says that the value is a field of the variable and not its value.
	isPath bool
	// isCaptured says that a function names the variable which can run in another call
	// than the one that declares it.
	isCaptured bool
}

// growthOf is why an array, a Set or a Map may get elements while it is read, or
// "" when it does not.
func (search *traversalSearch) growthOf(held *shimast.Node) string {
	analyzer := search.analyzer
	read := held
	held, isPath := search.lentValue(held)

	root := analyzer.rootBehind(held, search.lent, func(holderRoot) bool { return false })
	root.isPath = root.isPath || isPath

	if search.getsNoElement(held, root) {
		return search.guardGrowth(read)
	}

	name := nodeText(sourceFileOf(held), held)
	// The list in a field of what a parameter stands for has a name only where it is read.
	if isPath {
		held = read
	}

	return search.reasonOf(search.newGrowthSearch(held, root), read, name)
}

// reasonOf is growthOf for a value that code of the traversal can have, when the emitted code cannot
// make sure of its size.
func (search *traversalSearch) reasonOf(growth *growthSearch, read *shimast.Node, name string) string {
	added := growth.additionIn(search.code)

	counted := *search
	counted.longest = growth.longest

	waits := search.others && !search.analyzer.isHeldAlone(growth.root)

	switch {
	case added != nil:
	case !waits && growth.open == nil:
		return counted.reasonOfUnseen(growth, read)
	case counted.countsAdded(read):
		return ""
	case waits:
		return "other code runs at each await of the traversal, and it " + addsElement + name
	default:
		added = growth.open
	}

	return nodeText(sourceFileOf(added), added) + " at " + search.analyzer.location(sourceFileOf(added), added) +
		" " + addsElement + name + " during the traversal, and every added element is read too"
}

// reasonOfUnseen is reasonOf for a traversal in which only code can add an element that the program
// does not show.
func (search *traversalSearch) reasonOfUnseen(growth *growthSearch, read *shimast.Node) string {
	if growth.isAlone {
		return ""
	}

	return search.guardGrowth(read)
}

func (search *traversalSearch) newGrowthSearch(held *shimast.Node, root holderRoot) *growthSearch {
	growth := &growthSearch{
		analyzer: search.analyzer, whole: search.whole, held: held, root: root, isAlone: false, present: search.present,
		lent: maps.Clone(search.lent), context: settings.FirstElement, contexts: settings.FirstElement,
		functions: map[*shimast.Node][][]contextArgument{}, hidden: map[*shimast.Node][][]contextArgument{},
		running: map[*shimast.Node]bool{}, open: nil, laterValues: map[*shimast.Symbol]bool{}, isLaterCall: false,
		isHidden: false, searchedValues: false, added: nil, repeated: nil, removes: false, longest: settings.Zero,
	}
	growth.isAlone = root.origin == newOrigin && growth.isHeldOnce(root)

	return growth
}

// getsNoElement reports whether a value is made by the traversal itself and no code of it
// gets the value, or is a constant that no code makes larger.
func (search *traversalSearch) getsNoElement(held *shimast.Node, root holderRoot) bool {
	return !root.isPath &&
		(!search.isShared && search.analyzer.makesCollection(held) || search.analyzer.isFixedConstant(root))
}

// isFixedConstant reports whether a constant holds a value that no code makes larger.
func (analyzer *Analyzer) isFixedConstant(root holderRoot) bool {
	return root.symbol != nil && root.origin != parameterOrigin && root.origin != unknownOrigin &&
		analyzer.neverGrows(root.symbol)
}

// isHeldAlone reports whether the function around the traversal has made a value and
// nothing but its variable holds it.
func (analyzer *Analyzer) isHeldAlone(root holderRoot) bool {
	return root.origin == newOrigin && !root.isPath && analyzer.holdsAlone(root.symbol)
}

// inPassed searches code of the traversal, which can be an argument that stands for a
// function written somewhere else.
func (growth *growthSearch) inPassed(code *shimast.Node) {
	if code != nil && isLoop(code.Parent) && assignedExpression(code.Parent) == code &&
		code.Kind != shimast.KindVariableDeclarationList {
		forEachTarget(code, growth.inTarget)
	}

	if !growth.analyzer.isFunctionFromElsewhere(code) {
		growth.inCode(code)

		return
	}

	function := growth.analyzer.functionValue(code)
	if function == nil || function.Body() == nil || getsReceiver(function) {
		growth.inUnknown(code)

		return
	}

	growth.inHidden(function, func() {
		growth.inParameters(function)
		growth.inCode(function.Body())
	})
}

// additionIn is the first code of a traversal that can add an element which is read, or
// nil. The element that is read again counts only when the code can also take it away.
func (growth *growthSearch) additionIn(codes []*shimast.Node) *shimast.Node {
	for _, code := range codes {
		growth.inPassed(code)
	}

	if growth.added == nil && growth.removes {
		return growth.repeated
	}

	return growth.added
}

// lentValue is the expression that a parameter of a generator or of a callback stands for,
// and whether the value is a field of it. A new collection has no other name than the
// parameter that gets it.
func (search *traversalSearch) lentValue(held *shimast.Node) (*shimast.Node, bool) {
	isPath := false

	for range len(search.lent) {
		root := search.analyzer.rootOf(held)

		argument := search.lent[root.symbol]
		if argument == nil || search.analyzer.makesCollection(argument) {
			break
		}

		held, isPath = skipOuter(argument), isPath || root.isPath
	}

	return search.holderOf(held), isPath
}

// holderOf is the name of the first parameter that gets a new collection which the traversal
// makes itself, or the expression itself.
func (search *traversalSearch) holderOf(held *shimast.Node) *shimast.Node {
	name := held
	if !search.analyzer.makesCollection(held) {
		return held
	}

	for symbol, argument := range search.lent {
		parameter := symbol.ValueDeclaration()
		if skipOuter(argument) == held && (name == held || parameter.Pos() < name.Pos()) {
			name = parameter.Name()
		}
	}

	return name
}

// rootOf is the variable an expression starts with, through constants that only
// give it a second name.
func (analyzer *Analyzer) rootOf(expression *shimast.Node) holderRoot {
	root := holderRoot{symbol: nil, origin: unknownOrigin, isPath: false, isCaptured: false}

	expression = skipOuter(expression)
	for expression.Kind == shimast.KindPropertyAccessExpression {
		root.isPath = true
		expression = skipOuter(expression.Expression())
	}

	symbol := analyzer.namedVariable(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return root
	}

	declaration := symbol.ValueDeclaration()
	root.symbol = symbol
	root.isCaptured = !analyzer.runsWith(expression, declaration)

	switch {
	case declaration.Kind == shimast.KindParameter:
		if !analyzer.isAssignedAnywhere(symbol) {
			root.origin = parameterOrigin
		}

		return root
	case isConstantRest(declaration):
		return root.ofNew(declaration)
	case isConstant(symbol) && declaration.Initializer() != nil:
		return analyzer.rootOfConstant(root, declaration)
	default:
		return root
	}
}

// rootOfConstant is rootOf for an expression that starts with a constant, which its
// declaration can give a second name for another variable.
func (analyzer *Analyzer) rootOfConstant(root holderRoot, declaration *shimast.Node) holderRoot {
	given := skipOuter(declaration.Initializer())

	switch {
	case analyzer.makesCollection(given) || given.Kind == shimast.KindObjectLiteralExpression:
		return root.ofNew(declaration)
	case given.Kind == shimast.KindIdentifier || given.Kind == shimast.KindPropertyAccessExpression:
		same := analyzer.rootOf(given)
		same.isPath = same.isPath || root.isPath
		same.isCaptured = same.isCaptured || root.isCaptured

		return same
	default:
	}

	return root
}

// isConstantRest reports whether a declaration is that of rest in const [first, ...rest] = values.
func isConstantRest(declaration *shimast.Node) bool {
	return isRestOfList(declaration) && isConstantDeclaration(declaration.Parent.Parent)
}

// ofNew is the root for a constant whose declaration makes its value.
func (root holderRoot) ofNew(declaration *shimast.Node) holderRoot {
	root.origin = newOrigin
	if outerFunction(declaration) == nil {
		root.origin = moduleOrigin
	}

	return root
}

// namedVariable is the variable that an identifier names, through an import, or nil.
func (analyzer *Analyzer) namedVariable(identifier *shimast.Node) *shimast.Symbol {
	identifier = skipOuter(identifier)
	if identifier.Kind != shimast.KindIdentifier {
		return nil
	}

	variable, isKnown := analyzer.variables[identifier]
	if !isKnown {
		if symbol := analyzer.checker.GetSymbolAtLocation(identifier); symbol != nil {
			variable = analyzer.checker.SkipAlias(symbol)
		}

		analyzer.variables[identifier] = variable
	}

	return variable
}

// makesCollection reports whether an expression makes a new array, Set or Map
// that nothing else holds.
func (analyzer *Analyzer) makesCollection(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return true
	case shimast.KindNewExpression:
		callee := skipOuter(expression.Expression())

		return callee.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(callee) &&
			slices.Contains(append(typedArrays(), arrayTypeName, setTypeName, mapTypeName), callee.Text())
	case shimast.KindCallExpression:
		name := accessedName(skipOuter(expression.Expression()))

		return name != nil && analyzer.callsStandardLibrary(expression) &&
			slices.Contains(copyingMethods(), name.Text()) || analyzer.accumulatesNew(expression)
	default:
		return false
	}
}

// makesOwnObject reports whether a new expression gives an object that it makes itself. The
// constructor of a class can return another one, and so do Object and Proxy of the library
// (https://tc39.es/ecma262/#sec-object-value).
func (analyzer *Analyzer) makesOwnObject(made *shimast.Node) bool {
	callee := skipOuter(made.Expression())

	for class := analyzer.endingClassNamed(callee); class != nil; class = analyzer.endingClassNamed(callee) {
		if givesOther(constructorOf(class)) {
			return false
		}

		base := extendedClass(class)
		if base == nil {
			return true
		}

		callee = skipOuter(base)
	}

	return callee.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(callee) &&
		callee.Text() != objectTypeName && callee.Text() != proxyClass
}

// givesOther reports whether a constructor, or nil, returns a value.
func givesOther(constructor *shimast.Node) bool {
	return constructor != nil && holdsOutsideFunctions(constructor.Body(), func(node *shimast.Node) bool {
		return node.Kind == shimast.KindReturnStatement && node.Expression() != nil
	})
}

// copyingMethods are the functions of the standard library that return an array
// or a Set of their own making.
func copyingMethods() []string {
	return []string{
		mapMethod,
		filterMethod,
		flatMapMethod,
		flatMethod,
		sliceMethod,
		concatMethod,
		toSortedMethod,
		toReversedMethod,
		toSplicedMethod,
		withMethod,
		fromMethod,
		"of",
		keysMethod,
		valuesMethod,
		entriesMethod,
		splitMethod,
		spliceMethod,
		"toArray",
		unionMethod,
		intersectionMethod,
		differenceMethod,
		symmetricDifferenceMethod,
		"getOwnPropertyNames",
	}
}

// growingMethods are the methods that give an array, a Set or a Map a further
// element.
func growingMethods() []string {
	return []string{
		pushMethod,
		unshiftMethod,
		spliceMethod,
		addMethod,
		setMethod,
		getOrInsertMethod,
		getOrInsertComputedMethod,
	}
}

func shrinkingMethods() []string {
	return []string{popMethod, shiftMethod, spliceMethod, deleteMethod, clearMethod}
}

// inCode searches code, also the functions that are written in it: they can run
// during the traversal.
func (growth *growthSearch) inCode(node *shimast.Node) {
	if node == nil || isTypeNode(node) {
		return
	}

	growth.inNode(node)

	if assigned := assignedExpression(node); assigned != nil {
		forEachTarget(assigned, growth.inTarget)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		growth.inCode(part)

		return growth.added != nil
	})
}

func (growth *growthSearch) inNode(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression:
		growth.inCall(node)
	case shimast.KindNewExpression:
		growth.inNew(node)
	case shimast.KindPropertyAccessExpression:
		growth.inMember(node)
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		growth.inMembers(node, node.Expression())
		growth.inConversion(node)
	case shimast.KindObjectBindingPattern:
		growth.inMembers(node, node)
	case shimast.KindObjectLiteralExpression:
		growth.inLiteral(node)
	default:
		growth.inOther(node)
	}
}

// inOther is inNode for a node that is neither a call nor a use of a member.
func (growth *growthSearch) inOther(node *shimast.Node) {
	switch {
	case node.Kind == shimast.KindYieldExpression:
		// The traversal says itself that the reader runs at a yield, but yield* runs an iterator.
		if growth.analyzer.runsOwnIterator(node) {
			growth.inPlace(node, "")
		}
	case node.Kind == shimast.KindDeleteExpression && growth.analyzer.runsReaction(skipOuter(node.Expression())):
		growth.inPlace(skipOuter(node.Expression()), "")
	case node.Kind == shimast.KindDeleteExpression, node.Kind == shimast.KindAwaitExpression:
		// A deletion adds nothing, and the traversal says itself that others run.
	case growth.analyzer.runsUnseenCode(node):
		growth.inUnknown(node)
	default:
		growth.inConversion(node)
	}
}

// inConversion searches what a node runs when it turns an object into a text or a number.
func (growth *growthSearch) inConversion(node *shimast.Node) {
	if growth.analyzer.runsConversion(node) {
		growth.inPlace(node, "")
	}
}

// runsUnseenCode reports whether a node runs code that the search does not find by itself.
func (analyzer *Analyzer) runsUnseenCode(node *shimast.Node) bool {
	return runsUnknownCode(node) || analyzer.takesApart(node) || analyzer.runsOwnIterator(node)
}

// runsOwnIterator reports whether a node takes the elements of a value whose iterator is
// neither the one of an array, a Set or a Map nor a generator of the project.
func (analyzer *Analyzer) runsOwnIterator(node *shimast.Node) bool {
	return analyzer.runsIterator(node) &&
		!analyzer.isCollectionType(analyzer.checker.GetTypeAtLocation(iteratedPart(node))) &&
		!analyzer.holdsPageCollection(analyzer.checker.GetTypeAtLocation(iteratedPart(node))) &&
		analyzer.calledGenerator(skipOuter(iteratedPart(node))) == nil &&
		!analyzer.givesListIterator(iteratedPart(node))
}

// givesListIterator reports whether an expression such as row.entries() gives the
// iterator of the library over an array, a Set or a Map, or over the matches of a text: its
// steps run no code of the project.
func (analyzer *Analyzer) givesListIterator(expression *shimast.Node) bool {
	viewed, isView := analyzer.viewOf(expression)

	return isView && analyzer.stepsPlainly(viewed) || analyzer.givesMatches(skipOuter(expression))
}

// givesMatches reports whether an expression is text.matchAll(/a/gu). Each step calls exec
// of a copy of the regular expression, so a literal has to stand there, and the program may
// not give this method another function
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexp-prototype-matchall).
func (analyzer *Analyzer) givesMatches(call *shimast.Node) bool {
	if !isMethodCall(call, matchAllMethod) || len(call.Arguments()) != singleArgument {
		return false
	}

	pattern := skipOuter(call.Arguments()[settings.FirstArgument])

	return pattern.Kind == shimast.KindRegularExpressionLiteral &&
		analyzer.isPrimitive(skipOuter(call.Expression()).Expression()) && analyzer.libraryCall(call) != "" &&
		!analyzer.isReplaced(execMethod) && !analyzer.searchListReplacements().texts &&
		analyzer.searchListReplacements().changed == ""
}

// matchesPlainly reports whether the steps of text.matchAll(pattern) are those of the library:
// each step calls exec of a copy of the pattern, which no code of the program gives another
// function, or a written regular expression stands there
// (https://tc39.es/ecma262/#sec-regexpexec).
func (analyzer *Analyzer) matchesPlainly(call *shimast.Node) bool {
	if analyzer.givesMatches(call) {
		return true
	}

	if len(call.Arguments()) != singleArgument || analyzer.isReplaced(execMethod) {
		return false
	}

	pattern := skipOuter(call.Arguments()[settings.FirstArgument])
	if symbol := analyzer.namedVariable(pattern); symbol != nil && isConstant(symbol) &&
		symbol.ValueDeclaration().Initializer() != nil {
		pattern = skipOuter(symbol.ValueDeclaration().Initializer())
	}

	return pattern.Kind == shimast.KindRegularExpressionLiteral || !analyzer.declaresMember(execMethod)
}

// stepsPlainly reports whether an expression is an array, a Set or a Map with the
// operations of the library.
func (analyzer *Analyzer) stepsPlainly(expression *shimast.Node) bool {
	return analyzer.isCollectionType(analyzer.checker.GetTypeAtLocation(expression)) &&
		analyzer.replacedOperationOf(expression) == ""
}

// inNew searches the code that a new runs.
func (growth *growthSearch) inNew(node *shimast.Node) {
	analyzer := growth.analyzer

	switch {
	case analyzer.choosesLibraryClass(node):
	case analyzer.endingClassNamed(skipOuter(node.Expression())) != nil:
		growth.inConstruction(node)
	case !analyzer.callsPlatform(node):
		growth.inOtherCall(node)
	case !growth.givesArguments(node, skipOuter(node.Expression())):
		growth.adds(node)
	default:
		growth.inFunctionOfLibrary(node)
	}
}

// methodsChosen are the methods of a list between which a call such as list[up ? "push" : "unshift"](value)
// chooses, when each one only adds or takes elements and runs no code of the project, or nil. A name in a
// variable is none of them, because an assertion can give it a type that does not hold.
func (analyzer *Analyzer) methodsChosen(call, callee *shimast.Node) []string {
	if callee.Kind != shimast.KindElementAccessExpression || !analyzer.arePrimitive(call.Arguments()) {
		return nil
	}

	names, isKnown := chosenTexts(callee.AsElementAccessExpression().ArgumentExpression)
	list := callee.Expression()

	if !isKnown || !analyzer.isAlwaysList(analyzer.checker.GetTypeAtLocation(list)) ||
		analyzer.replacedOperationOf(list, names...) != "" || !all(names, func(name string) bool {
		return slices.Contains([]string{pushMethod, unshiftMethod, popMethod, shiftMethod}, name) &&
			!analyzer.givesMethod(list, name)
	}) {
		return nil
	}

	return names
}

// chosenTexts are the texts between which an expression chooses, and whether it gives nothing else.
func chosenTexts(expression *shimast.Node) ([]string, bool) {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindStringLiteral {
		return []string{expression.Text()}, true
	}

	if expression.Kind != shimast.KindConditionalExpression {
		return nil, false
	}

	var texts []string

	for _, choice := range choicesOf(expression) {
		chosen, isKnown := chosenTexts(choice)
		if !isKnown {
			return nil, false
		}

		texts = append(texts, chosen...)
	}

	return texts, true
}

// inOtherCall searches what a call runs whose function no name of the project always stands
// for, such as the method of a class: every function that the call graph shows there.
func (growth *growthSearch) inOtherCall(call *shimast.Node) {
	if growth.analyzer.declarationOfCall(call) == nil {
		growth.inUnknown(call)
	} else {
		growth.inPlace(call, "")
	}
}

// inFunctionOfLibrary searches the code of the project that a function of the library runs.
// inArguments and inMethod judge what the function does itself.
func (growth *growthSearch) inFunctionOfLibrary(call *shimast.Node) {
	if growth.analyzer.stepsList(call) {
		return
	}

	if name := growth.analyzer.libraryCall(call); name == "" ||
		runsGenerator(name) && !growth.analyzer.derivesShown(call) || !growth.knowsArguments(call) {
		growth.inUnknown(call)
	} else {
		growth.inPlace(call, name)
	}
}

// knowsArguments reports whether the search sees every function that the library calls back at a call,
// or leaves the addition of one that code outside of the program gives to the count in the emitted code.
func (growth *growthSearch) knowsArguments(call *shimast.Node) bool {
	if growth.analyzer.takesKnownArguments(call) {
		return true
	}

	if !growth.canReach(call) || !growth.analyzer.takesGivenFunctions(call) {
		return false
	}

	growth.open = cmp.Or(growth.open, call)

	return true
}

// derivesShown reports whether a call such as numbers().take(3) makes an iterator over a generator or a
// list that is written in front of it. The search reads the code of its steps there: the body of the
// generator and the functions given on the way
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-iterator.prototype.take). A step
// of flatMap also reads what its function gives, which can be made at another place.
func (analyzer *Analyzer) derivesShown(call *shimast.Node) bool {
	return slices.ContainsFunc([]string{mapMethod, filterMethod, takeMethod}, func(method string) bool {
		source := analyzer.receiverOf(call, method)
		if source == nil {
			return false
		}

		return analyzer.makesIterator(source) || analyzer.derivesShown(source)
	})
}

// makesIterator reports whether an expression calls a generator of the project, or gives the iterator
// of the library over a list, a Set or a Map.
func (analyzer *Analyzer) makesIterator(expression *shimast.Node) bool {
	return analyzer.calledGenerator(skipOuter(expression)) != nil || analyzer.givesListIterator(expression)
}

// stepsList reports whether a call is a step of an iterator that the library makes there over a list, a
// Set or a Map, as in map.keys().next(): it runs no code of the project.
func (analyzer *Analyzer) stepsList(call *shimast.Node) bool {
	iterator := analyzer.receiverOf(call, nextName)

	return iterator != nil && analyzer.givesListIterator(iterator)
}

// inPlace searches the code of the project that a node runs, when the call graph knows all of
// it and every function of the library there, except one, changes nothing.
func (growth *growthSearch) inPlace(node *shimast.Node, except string) {
	place, isKnown := growth.analyzer.runsAtPlace(node)
	if !isKnown && growth.canReach(node) && growth.analyzer.callsGivenFunction(node) {
		growth.open = cmp.Or(growth.open, node)
		isKnown = true
	}

	if !isKnown || !growth.analyzer.readsOnly(place, except) {
		growth.inUnknown(node)

		return
	}

	wasHidden := growth.isHidden
	growth.isHidden = true

	for _, run := range place.runs {
		if !isWrittenIn(node, run.code) {
			growth.inRun(node, run)
		}
	}

	growth.isHidden = wasHidden
}

// inRun searches one code that a node runs. An earlier call can have made it, as in inHidden.
// The parameters stand for the arguments only where the call gives them position by position.
func (growth *growthSearch) inRun(node *shimast.Node, run graphRun) {
	switch {
	case isClass(run.code) && node.Kind == shimast.KindNewExpression:
		growth.inClass(run.code, node)
	case isClass(run.code):
		growth.inHiddenClass(run.code, node)
	case !isCode(run.code):
		growth.inUnknown(node)
	case run.direct:
		growth.inFunction(node, run.code)
	default:
		growth.inHidden(run.code, func() {
			growth.inParameters(run.code)
			growth.inCode(run.code.Body())
		})
	}
}

// inLiteral searches the getters that an object literal runs when it copies the fields
// of other objects.
func (growth *growthSearch) inLiteral(literal *shimast.Node) {
	for _, name := range growth.analyzer.namesReadBy(literal) {
		if name.symbol == nil {
			growth.inUnknown(literal)
		} else {
			growth.inAccessors(literal, growth.analyzer.accessorsNamed(name.symbol.Name(), readAccess, nil))
		}
	}
}

// inMember searches the code that a use of a field can run. An interface does not say
// whether the object has a getter or a setter, so every one of the program with this
// name counts, also for a field of the library: an object of the project can have the
// type Error. A read runs no operation of a list: one that a class of the project declares
// runs where it is called (inLibrary).
func (growth *growthSearch) inMember(access *shimast.Node) {
	analyzer := growth.analyzer

	switch {
	case analyzer.checker.GetSymbolAtLocation(access.Name()) == nil:
		growth.inUnknown(access)
	case analyzer.isPrimitive(access.Expression()) ||
		analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(access.Expression())),
		access.Name().Text() == lengthProperty && analyzer.hasLengthOfList(access.Expression()) &&
			analyzer.replacedOperationOf(access.Expression()) == "":
	default:
		accessors := analyzer.accessorsNamed(access.Name().Text(), accessOf(access), access.Expression())
		if analyzer.callsGlobalObject(access) {
			accessors = slices.DeleteFunc(accessors, func(code *shimast.Node) bool {
				return code.Kind == shimast.KindDecorator
			})
		}

		growth.inAccessors(access, accessors)
	}
}

// callsGlobalObject reports whether a use of a member is a call such as Math.max(1, 2)
// of an object of the library that the program only uses to reach its members. No
// decorator gives such an object a member: it does so only for its own class.
func (analyzer *Analyzer) callsGlobalObject(access *shimast.Node) bool {
	object := skipOuter(access.Expression())

	return callOf(access) != nil && object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object) &&
		!analyzer.givesGlobal(object.Text())
}

// givesGlobal reports whether the program names an object of the library in another way
// than in front of a member, and can give another value for it, as in
// globalThis.Math = other or Object.assign(globalThis, { Math: other }).
func (analyzer *Analyzer) givesGlobal(name string) bool {
	if gives, isKnown := analyzer.givenGlobals[name]; isKnown {
		return gives
	}

	gives := slices.ContainsFunc(analyzer.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return !file.IsDeclarationFile && hasPart(file.AsNode(), func(part *shimast.Node) bool {
			switch part.Kind {
			case shimast.KindIdentifier:
				return part.Text() == name && !isOnlyRead(part) && !analyzer.isOnlyCalledBack(part)
			case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
				return part.Text() == name
			default:
				return false
			}
		})
	})
	analyzer.givenGlobals[name] = gives

	return gives
}

// isOnlyRead reports whether an identifier stands where nothing can write it: as the
// function of a call or of a new, as the object of a member, as a type or a base class, or
// in instanceof.
func isOnlyRead(identifier *shimast.Node) bool {
	switch parent := identifier.Parent; parent.Kind {
	case shimast.KindTypeReference, shimast.KindExpressionWithTypeArguments:
		return true
	case shimast.KindBinaryExpression:
		return parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindInstanceOfKeyword
	default:
		return (isCallKind(parent.Kind) || parent.Kind == shimast.KindPropertyAccessExpression) &&
			calleeOf(parent) == identifier
	}
}

// isOnlyCalledBack reports whether an identifier is the function that a method of a list, a Set or a Map
// calls back, as in parts.filter(Boolean): the method calls it and gives it to nobody
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.filter).
func (analyzer *Analyzer) isOnlyCalledBack(identifier *shimast.Node) bool {
	call := identifier.Parent
	if call.Kind != shimast.KindCallExpression || analyzer.recursion == nil ||
		slices.Index(call.Arguments(), identifier) != settings.FirstArgument {
		return false
	}

	return analyzer.isMethodOfCollection(skipOuter(call.Expression())) &&
		analyzer.recursion.graph.ending()[analyzer.libraryCall(call)].callbacks == runsCallbacks
}

// inMembers does the same for the fields that a node reads or writes without naming
// one.
func (growth *growthSearch) inMembers(node, object *shimast.Node) {
	if accessors, isKnown := growth.analyzer.accessorsOf(node, object); isKnown {
		growth.inAccessors(node, accessors)
	} else {
		growth.inUnknown(node)
	}
}

// inAccessors searches the code of getters and setters. Their parameters stand for no
// argument, so they can hold every value. What a Proxy, a decorator or a function that
// defines members does is not known.
func (growth *growthSearch) inAccessors(node *shimast.Node, accessors []*shimast.Node) {
	for _, accessor := range accessors {
		if accessor.Kind != shimast.KindGetAccessor && accessor.Kind != shimast.KindSetAccessor ||
			accessor.Body() == nil {
			growth.inUnknown(node)

			return
		}

		growth.inHidden(accessor, func() {
			growth.inParameters(accessor)
			growth.inCode(accessor.Body())
		})
	}
}

// inParameters searches what the parameters of a function run: their patterns and their
// default values.
func (growth *growthSearch) inParameters(function *shimast.Node) {
	for _, pattern := range parameterPatterns(function) {
		growth.inNode(pattern)
	}

	growth.inCodes(parameterCode(function))
}

func (growth *growthSearch) inCodes(codes []*shimast.Node) {
	for _, code := range codes {
		growth.inCode(code)
	}
}

// iteratedPart is the expression whose elements a node takes, or the node itself.
func iteratedPart(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindSpreadElement || node.Kind == shimast.KindForOfStatement ||
		node.Kind == shimast.KindYieldExpression {
		return node.Expression()
	}

	// The pattern in const [key] = map.keys() has the type of an iterator, and only its value shows
	// that it is the one of the library.
	if node.Kind == shimast.KindArrayBindingPattern && node.Parent.Kind == shimast.KindVariableDeclaration &&
		node.Parent.Initializer() != nil {
		return node.Parent.Initializer()
	}

	return node
}

// inTarget records an element or a length that is assigned: it can make an array
// longer. A write to an object from outside can run code.
func (growth *growthSearch) inTarget(target *shimast.Node) {
	switch target.Kind {
	case shimast.KindElementAccessExpression:
		growth.inElement(target)
	case shimast.KindPropertyAccessExpression:
		isLength := target.Name().Text() == lengthProperty

		switch {
		case isLength && growth.mayBeHeld(target.Expression()):
			growth.inLength(target)
		case isLength && growth.analyzer.isArrayLike(growth.analyzer.presentType(target.Expression())):
			// The length of a list is a field of its own that no setter stands behind
			// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-array-exotic-objects).
		default:
			growth.inWrite(target)
		}
	default:
	}
}

// inLength is inTarget for the length of a list. A smaller one takes elements away. A written number
// is a limit that no round moves, and a list with a limit comes to its end: its iterator takes
// each index once (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-createarrayiterator).
func (growth *growthSearch) inLength(target *shimast.Node) {
	assignment := withOuter(target).Parent
	growth.removes = true

	if longest, isWritten := assignedNumber(assignment); isWritten {
		growth.longest = max(growth.longest, longest)

		return
	}

	isLess := assignment.Kind == shimast.KindBinaryExpression &&
		lessensLength(assignment, func(expression *shimast.Node) bool {
			return growth.analyzer.isSamePath(expression, target)
		})

	if !isLess && !isDecrement(assignment) {
		growth.adds(target)
	}
}

// assignedNumber is the written number that an assignment gives its target, and whether it does.
func assignedNumber(assignment *shimast.Node) (int, bool) {
	if assignment.Kind != shimast.KindBinaryExpression || isDefaultInPattern(assignment) ||
		assignment.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
		return settings.Zero, false
	}

	number, isNumber := literalNumber(assignment.AsBinaryExpression().Right)
	if !isNumber || number != math.Trunc(number) || number < settings.Zero || number > longestArray {
		return settings.Zero, false
	}

	return int(number), true
}

// isDecrement reports whether an expression subtracts one from its operand.
func isDecrement(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindPrefixUnaryExpression:
		return expression.AsPrefixUnaryExpression().Operator == shimast.KindMinusMinusToken
	case shimast.KindPostfixUnaryExpression:
		return expression.AsPostfixUnaryExpression().Operator == shimast.KindMinusMinusToken
	default:
		return false
	}
}

// inElement is inTarget for an element.
func (growth *growthSearch) inElement(target *shimast.Node) {
	analyzer := growth.analyzer
	list := target.Expression()

	if longest, isWritten := analyzer.writtenLength(target); isWritten {
		growth.longest = max(growth.longest, longest)
	} else if !analyzer.writesPage(target) && growth.mayBeHeld(list) {
		growth.addsKey(target, target.AsElementAccessExpression().ArgumentExpression)
	} else if !analyzer.isCollectionType(analyzer.checker.GetTypeAtLocation(list)) {
		growth.inWrite(target)
	}
}

// writtenLength is the length that a list has at least behind a write to an element at a written
// number, as in list[4] = value, and whether the node is such a write. A list that is longer keeps its
// length (https://tc39.es/ecma262/#sec-array-exotic-objects-defineownproperty-p-desc). So these writes
// give the list no more elements than the largest of them says, however often they run, and an
// iterator over a list goes to the next position with each step.
func (analyzer *Analyzer) writtenLength(target *shimast.Node) (int, bool) {
	index, isNumber := literalNumber(target.AsElementAccessExpression().ArgumentExpression)
	if !isNumber || index != math.Trunc(index) || index >= longestArray ||
		!analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(target.Expression())) {
		return settings.Zero, false
	}

	return int(index) + nextElement, true
}

// definedLength is writtenLength for Object.defineProperty(list, "4", { value }), whose descriptor is written
// there with fields that hold their values: reading it runs no code, and the element gets no getter
// (https://tc39.es/ecma262/#sec-object.defineproperty).
func (analyzer *Analyzer) definedLength(call *shimast.Node) (int, bool) {
	given := call.Arguments()
	if len(given) != argumentsOfDefine || !analyzer.definesHere(call) ||
		!analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(given[settings.FirstArgument])) ||
		!holdsPlainFields(skipOuter(given[len(given)-singleArgument])) {
		return settings.Zero, false
	}

	key := skipOuter(given[settings.SecondArgument])
	if key.Kind != shimast.KindStringLiteral {
		return settings.Zero, false
	}

	index, parseError := strconv.Atoi(key.Text())
	if parseError != nil || strconv.Itoa(index) != key.Text() || index < settings.Zero || index >= longestArray {
		return settings.Zero, false
	}

	return index + nextElement, true
}

// definesHere reports whether a call is one of Object.defineProperty of the library.
func (analyzer *Analyzer) definesHere(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())

	return accessedNameIs(callee, definePropertyMethod) && analyzer.isGlobalLibrary(skipOuter(callee.Expression())) &&
		accessedNameIsOf(skipOuter(callee.Expression()), objectTypeName) && !analyzer.isReplacedCallee(callee)
}

// holdsPlainFields reports whether an expression is a descriptor without a getter, a setter or a field that is
// read from one.
func holdsPlainFields(descriptor *shimast.Node) bool {
	return givesOnlyData(descriptor) && all(descriptor.Properties(), func(property *shimast.Node) bool {
		return property.Kind != shimast.KindGetAccessor && property.Kind != shimast.KindSetAccessor
	})
}

// addsKey records code that adds an element with a key. The one that is read again adds
// nothing, unless it was taken away.
func (growth *growthSearch) addsKey(code, key *shimast.Node) {
	variable := growth.analyzer.namedVariable(growth.resolved(key))
	if variable != nil && growth.present[variable] {
		growth.repeats(code)
	} else {
		growth.adds(code)
	}
}

// inWrite judges a write to a field of an object that no literal of the function
// makes. inMember searches the setters of the program. What a field of a package
// or of the language does when it is written is not known, and neither is it for a calculated
// name of an object that can be one of these. The setter of an object of another
// program, which can add an element too, is stopped by the check of guardGrowth.
func (growth *growthSearch) inWrite(target *shimast.Node) {
	if growth.analyzer.writesCode(target) {
		growth.inPlace(target, "")
	}

	root := growth.rootBehind(target.Expression())
	if root.symbol != nil && root.origin == newOrigin && !root.isPath {
		return
	}

	if !growth.analyzer.writesOwnMember(target) && !growth.analyzer.writesPage(target) {
		growth.inUnknown(target)
	}
}

// writesOwnMember reports whether a write changes a member that a declaration of the
// project describes, or a calculated member of an object that is none of the platform and
// of no package: inMembers has searched the setters of the program for it.
func (analyzer *Analyzer) writesOwnMember(target *shimast.Node) bool {
	if target.Kind == shimast.KindElementAccessExpression {
		return analyzer.namesOwnObjects(target.Expression())
	}

	symbol := analyzer.checker.GetSymbolAtLocation(target.Name())

	return symbol != nil && !isDeclaredOutside(symbol)
}

func (growth *growthSearch) adds(code *shimast.Node) {
	if growth.added == nil {
		growth.added = code
	}
}

func (growth *growthSearch) repeats(code *shimast.Node) {
	if growth.repeated == nil {
		growth.repeated = code
	}
}

// inCall follows a call into a function of the project, and knows the methods of
// the standard library.
func (growth *growthSearch) inCall(call *shimast.Node) {
	callee := skipOuter(call.Expression())

	if callsBaseClass(call) {
		growth.inBaseClass(classAround(call), call)

		return
	}

	if function := growth.analyzer.codeCalled(call, callee); function != nil {
		growth.inFunction(call, function)

		return
	}

	if growth.analyzer.runsNoCode(call) || growth.analyzer.bindsForCall(call) {
		return
	}

	methods := growth.analyzer.methodsChosen(call, callee)
	for _, method := range methods {
		growth.inMethod(call, callee.Expression(), method)
	}

	if methods == nil {
		growth.inPlatform(call, growth.analyzer.heldMethod(callee))
	}
}

// inPlatform is inCall for a call that runs no function which the search can name.
func (growth *growthSearch) inPlatform(call, callee *shimast.Node) {
	// A variable with a method of the library in it that is no constant says nothing about
	// the object that the method changes, and neither does tools[0]. The type of (up ? more : Math.floor)
	// or of a field can name a function of the library where one of the project runs.
	switch {
	case !growth.analyzer.callsPlatform(call),
		callee.Kind != shimast.KindIdentifier && !growth.analyzer.namesPlatformMember(callee):
		growth.inOtherCall(call)
	case callee.Kind == shimast.KindIdentifier && !growth.analyzer.isPlatformName(callee):
		growth.inUnknown(call)
	default:
		growth.inLibrary(call, callee)
	}
}

// inSettled searches the getters that an async function runs: it reads then of what it
// gives back or waits for, before the code behind the call runs.
func (growth *growthSearch) inSettled(call *shimast.Node) {
	for _, name := range settledMembers() {
		growth.inAccessors(call, growth.analyzer.accessorsNamed(name, readAccess, nil))
	}
}

// inLibrary judges a call of the standard library: a method that adds an
// element, a function that gets the value itself, and a function that it calls
// back without the search seeing its code.
func (growth *growthSearch) inLibrary(call, callee *shimast.Node) {
	if longest, isWritten := growth.analyzer.definedLength(call); isWritten {
		growth.longest = max(growth.longest, longest)

		return
	}

	if name := accessedName(callee); name != nil {
		growth.inMethod(call, callee.Expression(), name.Text())
	}

	if callee.Kind == shimast.KindElementAccessExpression && growth.mayBeHeld(callee.Expression()) {
		growth.adds(call)
	}

	if !growth.givesArguments(call, callee) {
		growth.adds(call)
	}

	if growth.analyzer.runsReplacedOperation(callee) {
		growth.inUnknown(call)
	} else if growth.analyzer.runsProjectCode(call, callee) {
		growth.inFunctionOfLibrary(call)
	}
}

// inMethod judges what a method of the standard library does with its own object.
func (growth *growthSearch) inMethod(call, receiver *shimast.Node, method string) {
	if growth.analyzer.changesPage(call, receiver) {
		return
	}

	if slices.Contains(shrinkingMethods(), method) && growth.mayBeHeld(receiver) {
		growth.removes = true
	}

	if slices.Contains(growingMethods(), method) && growth.mayBeHeld(receiver) {
		growth.inGrowing(call, method)
	}
}

// givesArguments reports whether a function of the library that gets the value which is read
// leaves it as it is: a function that only reads what it gets does, and a method of an
// array, a Set or a Map changes its object and none of its arguments. A function such as
// Object.assign can change them.
func (growth *growthSearch) givesArguments(call, callee *shimast.Node) bool {
	analyzer := growth.analyzer
	name := analyzer.libraryCall(call)

	return name != "" && analyzer.recursion.graph.onlyReads(name) ||
		call.Kind == shimast.KindCallExpression && analyzer.isMethodOfCollection(callee) ||
		!slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
			return !isFunctionExpression(skipOuter(argument)) && growth.mayBeHeld(skipOuter(argument))
		})
}

// isMethodOfCollection reports whether a function is a member of an array, a Set or a
// Map.
func (analyzer *Analyzer) isMethodOfCollection(callee *shimast.Node) bool {
	return accessedName(callee) != nil &&
		analyzer.isCollectionType(analyzer.checker.GetTypeAtLocation(callee.Expression()))
}

// runsReplacedOperation reports whether a function is a method that the program
// replaces: a class of the project can stand behind the type of a list, and its method
// can change another one.
func (analyzer *Analyzer) runsReplacedOperation(callee *shimast.Node) bool {
	return analyzer.isMethodOfCollection(callee) && (analyzer.replacedOperationOf(callee.Expression()) != "" ||
		analyzer.givesMethod(callee.Expression(), accessedName(callee).Text()))
}

// runsProjectCode reports whether a function of the library can run code of the
// project that stands in none of its arguments: it converts an object, reads the
// fields of one, or takes a step of an iterator.
func (analyzer *Analyzer) runsProjectCode(call, callee *shimast.Node) bool {
	if accessedName(callee) == nil {
		return !analyzer.arePrimitive(call.Arguments())
	}

	receiver := callee.Expression()

	switch {
	case analyzer.isPrimitive(receiver):
		return !analyzer.arePrimitive(call.Arguments())
	case analyzer.isMethodOfCollection(callee):
		isConverting := slices.Contains([]string{
			joinMethod, toStringMember, toLocaleStringMember, sortMethod, toSortedMethod, concatMethod,
		}, accessedName(callee).Text())

		return isConverting && !analyzer.holdsPrimitives(receiver) || !analyzer.arePrimitive(call.Arguments())
	default:
		return true
	}
}

// runsGenerator reports whether a function of the library can run the code of a generator
// that the program made at another place.
func runsGenerator(name string) bool {
	owner, _, _ := strings.Cut(name, memberSeparator)

	return slices.Contains([]string{
		generatorTypeName, asyncGeneratorTypeName, iteratorTypeName, iteratorConstructor,
	}, owner)
}

// inGrowing judges a method that adds an element: to add the one that is read
// again adds nothing, unless it was taken away.
func (growth *growthSearch) inGrowing(call *shimast.Node, method string) {
	arguments := call.Arguments()

	switch {
	case len(arguments) == settings.EmptyLength, method == spliceMethod && !insertsBySplice(arguments):
	case method == pushMethod || method == unshiftMethod || method == spliceMethod:
		growth.adds(call)
	default:
		growth.addsKey(call, arguments[settings.FirstArgument])
	}
}

// insertsBySplice reports whether splice can put elements into its list: they stand behind the
// position and the number of the elements that it takes away.
func insertsBySplice(arguments []*shimast.Node) bool {
	const argumentsInFrontOfAdded = 2

	return len(arguments) > argumentsInFrontOfAdded || slices.ContainsFunc(arguments, isSpread)
}

// canReach reports whether code that the search does not see can have the value that is read.
func (growth *growthSearch) canReach(code *shimast.Node) bool {
	return !growth.isAlone || growth.gives(code)
}

// inUnknown judges code that the search does not see: it can add an element, unless
// the function around the traversal holds the value alone. Then only the functions
// that the unknown code can run are searched, because they can name the variable.
func (growth *growthSearch) inUnknown(code *shimast.Node) {
	if growth.canReach(code) {
		growth.adds(code)
	} else {
		growth.inValues()
	}
}

// gives reports whether code names the variable that the value belongs to, or
// another one that can hold the same value.
func (growth *growthSearch) gives(code *shimast.Node) bool {
	if code.Kind == shimast.KindIdentifier || code.Kind == shimast.KindPropertyAccessExpression {
		return growth.givesNamed(code)
	}

	found := false

	code.ForEachChild(func(part *shimast.Node) bool {
		found = growth.gives(part)

		return found
	})

	return found
}

// givesNamed is gives for a name and for the access of a field.
func (growth *growthSearch) givesNamed(code *shimast.Node) bool {
	root := growth.rootBehind(code)
	if root.symbol != nil && root.symbol == growth.root.symbol {
		return !growth.isOfLaterCall(code)
	}

	if code.Kind == shimast.KindIdentifier {
		return growth.analyzer.namedVariable(code) != nil && growth.mayBeHeld(code)
	}

	return callOf(code) == nil && growth.mayBeHeld(code) || growth.gives(code.Expression())
}

// mayBeHeld reports whether an expression can stand for the value that is read.
func (growth *growthSearch) mayBeHeld(expression *shimast.Node) bool {
	analyzer := growth.analyzer

	if !analyzer.canStandForSame(expression, growth.held) || growth.isNewList(expression) ||
		analyzer.isOnlyInField(expression, growth.held) || analyzer.isOnlyInField(growth.held, expression) {
		return false
	}

	// Such an object can be the one that an argument gives.
	if made := skipOuter(expression); made.Kind == shimast.KindNewExpression {
		return true
	}

	return !growth.areApart(growth.rootBehind(expression), growth.root) && !growth.isMadeAfter(expression) &&
		analyzer.canMeet(expression, growth.held) &&
		!analyzer.staysInside(expression, growth.held, growth.whole) &&
		!analyzer.areListsOfTwoObjects(expression, growth.held)
}

// isNewList reports whether an expression gives a list that is made while the traversal runs.
func (growth *growthSearch) isNewList(expression *shimast.Node) bool {
	return growth.analyzer.makesCollection(expression) || growth.isOfLaterCall(expression) ||
		growth.analyzer.isAccumulated(expression) && !growth.analyzer.isAccumulated(growth.held)
}

// isMadeAfter reports whether the function has got the value that is read from its
// caller, and the same call of the function has made every value of an expression.
func (growth *growthSearch) isMadeAfter(expression *shimast.Node) bool {
	if growth.root.origin != parameterOrigin || growth.root.isPath {
		return false
	}

	function := growth.root.symbol.ValueDeclaration().Parent

	return isInside(growth.whole, function) && growth.analyzer.isMadeIn(expression, function)
}

// isOnlyInField reports whether an expression reads a hidden field of this whose
// value nothing else holds, and another expression does not read the same field, of
// this or of another object.
func (analyzer *Analyzer) isOnlyInField(expression, other *shimast.Node) bool {
	field := analyzer.ownListField(expression)
	if field == nil || !analyzer.isHiddenMember(field.ValueDeclaration()) {
		return false
	}

	other = skipOuter(other)

	return other.Kind != shimast.KindPropertyAccessExpression ||
		analyzer.checker.GetSymbolAtLocation(other.Name()) != field
}

// areApart reports whether what two expressions start with never leads to the same
// value: one of them is held by its variable alone, both are made by code of their
// own, or one was made before the other. Two parameters are apart when every call in
// the program shows it, and so are a parameter and a list of a module; a call of
// another program that gives one value twice is stopped by the check of guardGrowth.
func (growth *growthSearch) areApart(one, other holderRoot) bool {
	if one.symbol == other.symbol {
		return false
	}

	return growth.isHeldOnce(one) || growth.isHeldOnce(other) || one.isMade() && other.isMade() ||
		growth.isOlder(one, other) || growth.isOlder(other, one) ||
		growth.analyzer.areNeverGiven(one, other) ||
		!growth.isOfEarlierCall(one, other) && growth.analyzer.areTwoParameters(one, other)
}

// isMade reports whether the code of the program makes the value of a variable where it
// declares the variable.
func (root holderRoot) isMade() bool {
	return root.symbol != nil && !root.isPath && (root.origin == newOrigin || root.origin == moduleOrigin)
}

// isOfEarlierCall reports whether one of the variables can be the one of an earlier
// call. Code that a value has can name such a variable, and its value can be older than
// this call, or be the one that this call reads.
func (growth *growthSearch) isOfEarlierCall(roots ...holderRoot) bool {
	return growth.isHidden && slices.ContainsFunc(roots, func(root holderRoot) bool { return root.isCaptured })
}

// isOlder reports whether the value of a parameter was made before the one of a
// constant: the function has got it before its code runs, and the constant is
// declared in this code or in a function that runs during the traversal.
func (growth *growthSearch) isOlder(parameter, constant holderRoot) bool {
	if parameter.origin != parameterOrigin || constant.origin != newOrigin || parameter.isPath || constant.isPath ||
		growth.isOfEarlierCall(constant) {
		return false
	}

	function := parameter.symbol.ValueDeclaration().Parent
	home := outerFunction(constant.symbol.ValueDeclaration())

	return isInside(constant.symbol.ValueDeclaration(), function) ||
		home != nil && len(growth.functions[home])+len(growth.hidden[home]) > settings.EmptyLength &&
			!isInside(function, home)
}

// isHeldOnce reports whether nothing but a variable holds its value while the
// traversal runs, so that no other expression stands for it.
func (growth *growthSearch) isHeldOnce(root holderRoot) bool {
	if root.symbol == nil || root.isPath {
		return false
	}

	if growth.lent[root.symbol] != nil && root.origin == newOrigin {
		return growth.analyzer.isOnlyParameter(root.symbol, growth.whole)
	}

	return growth.analyzer.isOnlyHolder(root.symbol, growth.whole)
}

// canStandForSame reports whether two expressions can stand for the same value: an array
// is no Set, a Set no Map, and an expression that makes an object gives a new one.
// Every other type that is not primitive can be each, also an interface with one
// method of a Set.
func (analyzer *Analyzer) canStandForSame(expression, held *shimast.Node) bool {
	switch made := skipOuter(expression); made.Kind {
	case shimast.KindObjectLiteralExpression, shimast.KindFunctionExpression, shimast.KindArrowFunction:
		return false
	case shimast.KindNewExpression:
		if analyzer.makesOwnObject(made) {
			return false
		}
	default:
	}

	first := analyzer.checker.GetTypeAtLocation(skipOuter(expression))
	second := analyzer.checker.GetTypeAtLocation(skipOuter(held))

	if !analyzer.isCollectionType(first) || !analyzer.isCollectionType(second) {
		return !isPrimitiveType(first) && !isPrimitiveType(second)
	}

	return slices.ContainsFunc(presentMembers(first), func(one *shimchecker.Type) bool {
		return slices.ContainsFunc(presentMembers(second), func(other *shimchecker.Type) bool {
			return analyzer.areOneKind(one, other)
		})
	})
}

// areOneKind reports whether two collections can be the same one by their types.
func (analyzer *Analyzer) areOneKind(first, second *shimchecker.Type) bool {
	one, other := analyzer.collectionNames(first), analyzer.collectionNames(second)

	return slices.ContainsFunc(one, func(name string) bool { return slices.Contains(other, name) })
}

// isFunctionFromElsewhere reports whether code is an argument of a call that can be a
// function written somewhere else.
func (analyzer *Analyzer) isFunctionFromElsewhere(code *shimast.Node) bool {
	return code != nil && code.Parent != nil &&
		(code.Parent.Kind == shimast.KindCallExpression || code.Parent.Kind == shimast.KindNewExpression) &&
		!isFunctionExpression(skipOuter(code)) && analyzer.mayBeFunction(code)
}

// mayBeFunction reports whether an argument can be a function whose code the
// search does not see.
func (analyzer *Analyzer) mayBeFunction(argument *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(argument)

	return current == nil || !isPrimitiveType(current) && analyzer.checker.TypeHasCallOrConstructSignatures(current)
}
