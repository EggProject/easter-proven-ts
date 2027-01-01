package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file says what a place of the program runs, by the call graph: which code of the
// project, and which functions of the library. The searches for what a loop makes larger
// go on in that code.

// placeCalls is what the call graph notes about a place beside its edges.
type placeCalls struct {
	// library are the names of the functions of the library that run there.
	library map[string]bool
	// turns are the calls that start a new turn of the function around them. They are no edges,
	// because the function does not run itself again before it ends, but a round of a loop
	// runs its code up to the first await.
	turns []graphRun
	// isOpen says that the place calls a value that code outside of the project gives.
	isOpen bool
	// callsBack says that a function of the library calls back a value there that code outside of
	// the project gives, such as send in parts.forEach(send).
	callsBack bool
	// isUndecided says that the target or the end of the call is not known.
	isUndecided bool
	// onLibraryObject says that the object of the call can be one that the library made,
	// such as a Set behind a class of the project with a method add.
	onLibraryObject bool
}

// callsAt is what the graph notes about a place.
func (graph *callGraph) callsAt(site *shimast.Node) *placeCalls {
	calls, found := graph.calls[site]
	if !found {
		calls = &placeCalls{
			library: map[string]bool{}, turns: nil, isOpen: false, callsBack: false, isUndecided: false,
			onLibraryObject: false,
		}
		graph.calls[site] = calls
	}

	return calls
}

// noteCall tells the graph what the values say about the function and the object of a call.
func (flow *programFlow) noteCall(call *callFlow) {
	isOutside := func(held *entity) bool { return held.kind == outsideEntity }

	if call.runsGroup || slices.ContainsFunc(call.values, func(held *entity) bool {
		return held.kind != libraryEntity && held.kind != objectEntity
	}) {
		// Another function than the one of the page can run there.
		delete(flow.graph.once, call.site)
	}

	if slices.ContainsFunc(call.values, isOutside) {
		flow.graph.callsAt(call.site).isOpen = true
	}

	if call.receiver.holdsAny(map[*entity]bool{}, func(held *entity) bool {
		return !isOutside(held) && !flow.isOwnObject(held)
	}) {
		flow.graph.callsAt(call.site).onLibraryObject = true
	}
}

// isOwnObject reports whether an entity is a function, a class, an object of a class or a
// literal of the project, that has nothing from the library.
func (flow *programFlow) isOwnObject(held *entity) bool {
	switch held.kind {
	case functionEntity:
		return true
	case classEntity, objectEntity:
		return !held.mixed && held.node != nil && !flow.belongsToLibrary(held) &&
			(isClass(held.node) || held.node.Kind == shimast.KindObjectLiteralExpression)
	default:
		return false
	}
}

// placeRun is what a place runs.
type placeRun struct {
	// runs are the edges to the code of the project.
	runs []graphRun
	// library are the names of the functions of the library, in the order of the alphabet.
	library []string
}

// placeAnswer is what runsAtPlace found.
type placeAnswer struct {
	run     placeRun
	isKnown bool
}

// runsAtPlace is what a place runs, and whether all of it is known: no function that the
// graph does not follow, and no value that code outside of the project gives. The method
// of a class can be overridden there too, and an object from outside can have an accessor
// or toJSON of its own. What such code adds is counted while the loop runs, like
// everything that only other code can do.
func (analyzer *Analyzer) runsAtPlace(site *shimast.Node) (placeRun, bool) {
	if analyzer.recursion == nil {
		return placeRun{runs: nil, library: nil}, false
	}

	answer, found := analyzer.atPlaces[site]
	if !found {
		answer = analyzer.findRunsAt(site)
		analyzer.atPlaces[site] = answer
	}

	return answer.run, answer.isKnown
}

// findRunsAt is runsAtPlace for a place that nobody has asked for yet.
func (analyzer *Analyzer) findRunsAt(site *shimast.Node) placeAnswer {
	if analyzer.isUndecidedCall(site) {
		return placeAnswer{run: placeRun{runs: nil, library: nil}, isKnown: false}
	}

	library, isKnown := analyzer.libraryAtPlace(site)

	found := placeRun{runs: analyzer.graphRuns().runsAt(site), library: library}
	for _, place := range conversionPlaces(site) {
		found.runs = slices.Concat(found.runs, analyzer.graphRuns().runsAt(place))
	}

	if calls := analyzer.recursion.graph.calls[site]; calls != nil {
		found.runs = analyzer.withoutElements(site, slices.Concat(found.runs, calls.turns))
	}

	return placeAnswer{run: found, isKnown: isKnown}
}

// graphRuns are all edges of the call graph, by their places and by what they run.
func (analyzer *Analyzer) graphRuns() *runIndex {
	if analyzer.places == nil {
		analyzer.places = newRunIndex(analyzer.recursion.graph, func(graphRun) bool { return false })
	}

	return analyzer.places
}

// libraryAtPlace is runsAtPlace without the edges to the code of the project. A call of a member
// with a usual name has an edge to each member of that name, and few questions need them.
func (analyzer *Analyzer) libraryAtPlace(site *shimast.Node) ([]string, bool) {
	if analyzer.recursion == nil || analyzer.isUndecidedCall(site) {
		return nil, false
	}

	calls := analyzer.recursion.graph.calls[site]
	if calls == nil {
		return nil, true
	}

	return slices.Sorted(maps.Keys(calls.library)), !analyzer.callsUnknown(site, calls)
}

// withoutElements leaves out what a method of a list cannot run. The call graph keeps all
// values that stand behind one name of a collection together, so it can take a value in the
// list for the method. What the method itself calls back is not direct.
func (analyzer *Analyzer) withoutElements(site *shimast.Node, runs []graphRun) []graphRun {
	if !analyzer.callsMethodOfList(site) {
		return runs
	}

	return slices.DeleteFunc(slices.Clone(runs), func(run graphRun) bool { return run.direct })
}

// callsUnknown reports whether a place can run a function that the program does not show.
func (analyzer *Analyzer) callsUnknown(site *shimast.Node, calls *placeCalls) bool {
	return calls.isOpen && !analyzer.callsMethodOfClass(site) && !analyzer.callsMethodOfList(site) &&
		!analyzer.callsMethodOfNew(site) && !analyzer.callsKnownParameter(site) ||
		calls.onLibraryObject && analyzer.namesLibraryMethod(site)
}

// callsGivenFunction reports whether a call runs a function that code outside of the program
// gives, such as a parameter of an exported function, a method behind an interface or an element of a
// list from outside, and nothing else that is not known.
func (analyzer *Analyzer) callsGivenFunction(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || analyzer.recursion == nil || analyzer.isUndecidedCall(call) {
		return false
	}

	calls := analyzer.recursion.graph.calls[call]

	return calls != nil && calls.isOpen
}

// callsKnownParameter reports whether a call runs a parameter that every call of its function
// gives a function of the project. No other program can call this function, so the call graph
// has every function that the parameter can be.
func (analyzer *Analyzer) callsKnownParameter(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	parameter := analyzer.variableOf(call.Expression())

	return parameter != nil && functionOfParameter(parameter) != nil &&
		analyzer.everyCall(parameter, func(caller *shimast.Node) bool {
			argument := argumentGiven(caller, parameter)

			return argument != nil && analyzer.isFunctionOfProject(argument)
		})
}

// callsMethodOfList reports whether a call runs a method of the library on an array, a Set or
// a Map that has no other one. What such a list holds, for example the objects that a caller
// gives, says nothing about the function that is called.
func (analyzer *Analyzer) callsMethodOfList(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(call.Expression())

	return analyzer.isMethodOfCollection(callee) && !analyzer.runsReplacedOperation(callee) &&
		analyzer.libraryCall(call) != "" && analyzer.takesKnownArguments(call)
}

// callsMethodOfNew reports whether a call runs a method of the library on an object that new
// makes there, or that a constant holds which stands only in front of a member. No other code
// has this object, so none has given it another method, and the program gives none this name.
func (analyzer *Analyzer) callsMethodOfNew(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || !isMemberAccess(skipOuter(call.Expression())) {
		return false
	}

	object := analyzer.constantObject(skipOuter(skipOuter(call.Expression()).Expression()))
	if object.Kind != shimast.KindNewExpression || !analyzer.takesKnownArguments(call) {
		return false
	}

	// new Proxy and new Object give the methods of their argument.
	maker, isMade := strings.CutSuffix(analyzer.libraryCall(object), "Constructor.new")

	return isMade && maker != "Object" && strings.HasPrefix(analyzer.libraryCall(call), maker+".")
}

// constantObject is the value of a constant that stands only in front of a member, or the
// expression itself.
func (analyzer *Analyzer) constantObject(expression *shimast.Node) *shimast.Node {
	symbol := analyzer.variableOf(expression)
	if symbol == nil || !isNamedConstant(symbol.ValueDeclaration()) {
		return expression
	}

	if !analyzer.everyMention(symbol, func(use *shimast.Node) bool {
		parent := withOuter(use).Parent

		return use == symbol.ValueDeclaration().Name() ||
			isMemberAccess(parent) && parent.Expression() == withOuter(use)
	}) {
		return expression
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}

// conversionPlaces are the other places at which the graph has the conversions of a node: the
// parts of a template, and the declaration or the property that a computed name names.
func conversionPlaces(node *shimast.Node) []*shimast.Node {
	switch node.Kind {
	case shimast.KindTemplateExpression:
		return node.AsTemplateExpression().TemplateSpans.Nodes
	case shimast.KindComputedPropertyName:
		return []*shimast.Node{node.Parent}
	default:
		return nil
	}
}

// callsMethodOfClass reports whether a class of the project declares the function that a
// call runs: with its body, or as an abstract method, whose bodies the graph finds in the
// classes that extend the class. A write can give the object another function.
func (analyzer *Analyzer) callsMethodOfClass(call *shimast.Node) bool {
	declaration := analyzer.declarationOfCall(call)

	return declaration != nil && isClass(declaration.Parent) &&
		(isCode(codeOfOverload(declaration)) || declaration.ModifierFlags()&shimast.ModifierFlagsAbstract != noFlags) &&
		analyzer.isProjectFile(sourceFileOf(declaration)) && !analyzer.canReplaceMethod(declaration)
}

// canReplaceMethod reports whether the program can give an object of a class another value
// for a method: it writes a member with this name, or a value that the program does not show
// comes to the objects of the class under this name or under one that is not known.
func (analyzer *Analyzer) canReplaceMethod(method *shimast.Node) bool {
	if method.Name() == nil || method.Name().Kind == shimast.KindPrivateIdentifier {
		// Nothing can write a constructor or a method with a #.
		return false
	}

	if method.Name().Kind == shimast.KindComputedPropertyName {
		return true
	}

	name, instance := nameText(method.Name()), analyzer.givenFlow().class(method.Parent).instance

	if slices.ContainsFunc(analyzer.placesNamed(name), func(written *shimast.Node) bool {
		access := written.Parent

		return isMemberAccess(access) && accessedName(access) == written && isWriteTarget(access) &&
			analyzer.canBeOneOf([]*entity{instance}, access.Expression())
	}) {
		return true
	}

	members := instance.members

	return slices.ContainsFunc([]string{name, anyMember}, func(written string) bool {
		return members[written] != nil && slices.ContainsFunc(members[written].inOrder, (*entity).isGiven)
	})
}

// placesNamed are the identifiers and the texts of the program that are equal to a text, also
// those of a file that the configuration excludes.
func (analyzer *Analyzer) placesNamed(text string) []*shimast.Node {
	if analyzer.namings == nil {
		analyzer.namings = analyzer.collectNamings(analyzer.isProjectFile)
	}

	if analyzer.excludedNames == nil {
		analyzer.excludedNames = analyzer.collectNamings(func(file *shimast.SourceFile) bool {
			return !file.IsDeclarationFile && !analyzer.isProjectFile(file)
		})
	}

	names, isKnown := analyzer.placesOfText[text]
	if isKnown {
		return names
	}

	for _, place := range slices.Concat(analyzer.excludedNames.written[text], analyzer.namings.written[text]) {
		names = append(names, place.node)
	}

	analyzer.placesOfText[text] = names

	return names
}

// declarationOfCall is the declaration of the function that the checker finds for a call,
// a new or a tagged template, or nil.
func (analyzer *Analyzer) declarationOfCall(call *shimast.Node) *shimast.Node {
	switch call.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
	default:
		return nil
	}

	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil {
		return nil
	}

	return signature.Declaration()
}

// namesLibraryMethod reports whether a call that a declaration of the project describes
// names a method that an object of the library can have too.
func (analyzer *Analyzer) namesLibraryMethod(call *shimast.Node) bool {
	if !isCallKind(call.Kind) {
		// The place runs a method that it does not name, as using and a spread do.
		return true
	}

	declaration := analyzer.declarationOfCall(call)
	if declaration != nil && isPlatformFile(sourceFileOf(declaration)) {
		return false
	}

	name := accessedName(calleeOf(call))

	return name == nil || analyzer.recursion.graph.libraryMethods()[name.Text()]
}

// libraryMethods are the names of the methods of the library that end.
func (graph *callGraph) libraryMethods() map[string]bool {
	if graph.methods == nil {
		graph.methods = map[string]bool{}

		for name := range endingFunctions() {
			graph.methods[name[strings.LastIndex(name, memberSeparator)+singleMember:]] = true
		}
	}

	return graph.methods
}

// ending are the functions of the library that end.
func (graph *callGraph) ending() map[string]endingFunction {
	if graph.listed == nil {
		graph.listed = endingFunctions()
		for _, group := range pageWriters() {
			maps.Copy(graph.listed, group.members())
		}
	}

	return graph.listed
}

// heldMethod is what a constant holds as a method of the library, which its call runs: the
// Math.min of const low = Math.min, and the list.push of const put = list.push.bind(list), where the
// variable list stands for the same object as long as put exists. Every other callee is given back
// as it is.
func (analyzer *Analyzer) heldMethod(callee *shimast.Node) *shimast.Node {
	symbol := analyzer.variableOf(callee)
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
		return callee
	}

	held := skipOuter(symbol.ValueDeclaration().Initializer())
	if held.Kind == shimast.KindPropertyAccessExpression && analyzer.isPlatformName(skipOuter(held.Expression())) {
		return held
	}

	if method := analyzer.boundMethod(held); method != nil && (outerFunction(symbol.ValueDeclaration()) == nil ||
		analyzer.runsWith(callee, symbol.ValueDeclaration())) {
		return method
	}

	return callee
}

// boundMethod is the list.push of list.push.bind(list), or nil: the object of the method is the one that
// it is bound to, and a variable holds it that never gets another value.
func (analyzer *Analyzer) boundMethod(bind *shimast.Node) *shimast.Node {
	if bind.Kind != shimast.KindCallExpression || !analyzer.runsPlainly(bind, bindMethod) ||
		len(bind.Arguments()) != singleArgument {
		return nil
	}

	method := skipOuter(skipOuter(bind.Expression()).Expression())
	if method.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	object := analyzer.variableOf(method.Expression())
	if object == nil || object != analyzer.variableOf(bind.Arguments()[settings.FirstArgument]) ||
		analyzer.isAssignedAnywhere(object) {
		return nil
	}

	return method
}

// libraryCall is the name of the function of the library that a call or a new names, when
// this is a function that ends and that the program gives no other value, or "".
func (analyzer *Analyzer) libraryCall(call *shimast.Node) string {
	declaration := analyzer.declarationOfCall(call)
	if analyzer.recursion == nil || declaration == nil || !isPlatformFile(sourceFileOf(declaration)) {
		return ""
	}

	callee := analyzer.heldMethod(calleeOf(call))
	if analyzer.isReplacedCallee(callee) {
		return ""
	}

	name := listedName(libraryName(declaration))
	if _, isListed := analyzer.recursion.graph.ending()[name]; !isListed ||
		!analyzer.recursion.graph.onlyReads(name) && !analyzer.belongsToOwner(callee, name) {
		return ""
	}

	return name
}

// belongsToOwner reports whether a member of the library that changes its object stands on an
// object of the type that has it. In tools.add(1) with { add: all.add.bind(all) } the checker
// finds Set.add too, and it changes another object than tools. A generator that is called there and the
// iterator that list.values() makes have the methods of IteratorObject from the library.
func (analyzer *Analyzer) belongsToOwner(callee *shimast.Node, name string) bool {
	callee = skipOuter(callee)
	if !isMemberAccess(callee) {
		return true
	}

	owner, method, _ := strings.Cut(name, memberSeparator)
	object := analyzer.checker.GetTypeAtLocation(callee.Expression())

	return accessedName(callee) != nil && accessedName(callee).Text() == method &&
		(analyzer.isCollectionType(object) || analyzer.makesIterator(callee.Expression())) ||
		!slices.ContainsFunc(presentMembers(object), func(member *shimchecker.Type) bool {
			symbol := member.Symbol()

			return symbol == nil || !isPlatformSymbol(symbol) || symbol.Name() != owner
		})
}

// isReplacedCallee reports whether the program can give the function that a call names,
// or an object in front of it, another value. A name that is no global one of the platform
// says nothing about the function that it holds.
func (analyzer *Analyzer) isReplacedCallee(callee *shimast.Node) bool {
	callee = skipOuter(callee)

	switch {
	case callee.Kind == shimast.KindIdentifier:
		return !analyzer.isPlatformName(callee)
	case !isMemberAccess(callee):
		// Such as (up ? Math.ceil : Math.floor)(value).
		return true
	default:
	}

	name, object := accessedName(callee), skipOuter(callee.Expression())
	if name == nil || len(analyzer.accessorsNamed(name.Text(), readAccess, object)) > settings.EmptyLength {
		return true
	}

	return object.Kind == shimast.KindIdentifier && analyzer.isPlatformVariable(object) &&
		!analyzer.isPlatformName(object)
}

// isPlatformVariable reports whether an identifier names a variable that only the platform
// declares.
func (analyzer *Analyzer) isPlatformVariable(identifier *shimast.Node) bool {
	symbol := analyzer.variableOf(identifier)

	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength && isPlatformSymbol(symbol)
}

// isPlatformName reports whether an identifier names such a variable and the program gives
// it no other value.
func (analyzer *Analyzer) isPlatformName(identifier *shimast.Node) bool {
	return analyzer.isPlatformVariable(identifier) && !analyzer.isReplaced(identifier.Text()) &&
		!analyzer.givesGlobal(identifier.Text())
}

// onlyReads reports whether a function of the library changes nothing that was there before the call: the
// list of the functions that end says so (leaving), and every other function can change something.
func (graph *callGraph) onlyReads(name string) bool {
	return graph.ending()[listedName(name)].leaves
}

// readsOnly reports whether every function of the library that runs at a place, except one,
// changes nothing.
func (analyzer *Analyzer) readsOnly(found placeRun, except string) bool {
	return !slices.ContainsFunc(found.library, func(name string) bool {
		return listedName(name) != except && !analyzer.recursion.graph.onlyReads(name)
	})
}

// makesNewTarget reports whether a call is Object.assign with a new object as its target.
func makesNewTarget(name string, call *shimast.Node) bool {
	arguments := call.Arguments()

	return name == assigningFunction && len(arguments) > settings.EmptyLength &&
		skipOuter(arguments[settings.FirstArgument]).Kind == shimast.KindObjectLiteralExpression
}

// changesBytes reports whether a function of the library is a method of a typed array: what
// it changes are the numbers of this array
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-properties-of-the-%typedarrayprototype%-object).
func changesBytes(name string) bool {
	owner, _, _ := strings.Cut(name, memberSeparator)

	return slices.Contains(typedArrays(), owner)
}

// movesLastIndex reports whether a function of the library can write lastIndex of a regular
// expression that it gets or that it belongs to
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexpbuiltinexec).
func movesLastIndex(name string) bool {
	owner, method, _ := strings.Cut(name, memberSeparator)
	ofText := []string{matchMethod, matchAllMethod, replaceMethod, replaceAllMethod, searchMethod, splitMethod}

	return owner == regularExpressionName || owner == stringObject && slices.Contains(ofText, method)
}

// namesPlatformMember reports whether an expression reads a member that the platform declares, such as
// Math.floor or list.push.
func (analyzer *Analyzer) namesPlatformMember(expression *shimast.Node) bool {
	name := accessedName(expression)
	if name == nil {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength && isPlatformSymbol(symbol)
}

// isListedFunction reports whether an expression names a function of the platform that is in the list
// of the functions that end, such as Math.ceil, or chooses between such functions.
func (analyzer *Analyzer) isListedFunction(function *shimast.Node) bool {
	function = skipOuter(function)
	if functions := choicesOf(function); functions != nil {
		return all(functions, analyzer.isListedFunction)
	}

	object, name := function, function

	if isMemberAccess(function) {
		object, name = skipOuter(function.Expression()), accessedName(function)
	}

	if name == nil || object.Kind != shimast.KindIdentifier || analyzer.isReplaced(name.Text()) ||
		!analyzer.isGlobalLibrary(object) {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength || !isPlatformSymbol(symbol) {
		return false
	}

	return analyzer.isListedDeclaration(symbol.Declarations()[settings.FirstElement])
}

// isListedDeclaration reports whether a declaration of the platform is in the list of the functions
// that end.
func (analyzer *Analyzer) isListedDeclaration(declaration *shimast.Node) bool {
	_, isListed := analyzer.recursion.graph.ending()[listedName(libraryName(declaration))]

	return isListed
}

// choosesLibraryClass reports whether new makes an object of one of several classes of the library,
// without arguments, as in new (isWeak ? WeakSet : Set)(): no code of the program runs then.
func (analyzer *Analyzer) choosesLibraryClass(made *shimast.Node) bool {
	classes := choicesOf(skipOuter(made.Expression()))

	return classes != nil && len(made.Arguments()) == settings.EmptyLength &&
		all(classes, func(class *shimast.Node) bool { return analyzer.isGlobalLibrary(skipOuter(class)) })
}

// codeCalled is the function of the project that a call always runs, itself or through a method
// that hands its arguments on, or nil.
func (analyzer *Analyzer) codeCalled(call, callee *shimast.Node) *shimast.Node {
	if function := analyzer.calledCode(call, callee); function != nil {
		return function
	}

	return analyzer.functionHandedOn(call)
}

// functionHandedOn is the function of the project that a call runs through a method that hands its
// arguments on, as in add.call(undefined, 1), add.apply(undefined, [1]), add.bind(undefined, 1)() and
// Reflect.apply(add, undefined, [1]), or nil. argumentsGiven says which values it gets.
func (analyzer *Analyzer) functionHandedOn(call *shimast.Node) *shimast.Node {
	callee := skipOuter(call.Expression())

	var function *shimast.Node

	switch {
	case callee.Kind == shimast.KindCallExpression:
		return analyzer.functionBound(call)
	case callee.Kind != shimast.KindPropertyAccessExpression:
		return nil
	case analyzer.reflects(callee) && !analyzer.isReplaced(applyMethod) &&
		len(call.Arguments()) > settings.EmptyLength:
		function = call.Arguments()[settings.FirstArgument]
	case analyzer.runsPlainly(call, callMethod) || analyzer.runsPlainly(call, applyMethod):
		function = callee.Expression()
	default:
		return nil
	}

	return analyzer.functionValue(function)
}

// bindsForCall reports whether a call is add.bind(undefined, 1) in add.bind(undefined, 1)(): it only
// makes a function, and functionHandedOn knows which one runs then.
func (analyzer *Analyzer) bindsForCall(bind *shimast.Node) bool {
	call := withOuter(bind).Parent

	return call.Kind == shimast.KindCallExpression && skipOuter(call.Expression()) == bind &&
		analyzer.functionBound(call) != nil
}

// takesKnownArguments reports whether no argument of a call of the library runs code that
// the call graph does not show at the call: a function that the library calls has to be written
// there or be one that a name always stands for, and what is read element by element has to be a list, a
// Set or a Map, because the code of a generator belongs to the place that made it.
func (analyzer *Analyzer) takesKnownArguments(call *shimast.Node) bool {
	return analyzer.takesShownArguments(call, analyzer.isKnownFunction)
}

// takesGivenFunctions reports whether the only code that the program does not show at a call of the
// library are functions among its arguments that code outside of the program gives, as in
// parts.forEach(send): such a call runs what (part) => { send(part); } runs there. The call graph has
// every other value that these arguments can be.
func (analyzer *Analyzer) takesGivenFunctions(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || analyzer.recursion == nil || analyzer.isUndecidedCall(call) {
		return false
	}

	calls := analyzer.recursion.graph.calls[call]

	return calls != nil && calls.callsBack && analyzer.callsOnlyArguments(call, calls) &&
		analyzer.takesShownArguments(call, func(*shimast.Node) bool { return true })
}

// callsOnlyArguments reports whether the library runs at a call, and calls back only what the call gives
// it: no object there can have another function than the one of the library.
func (analyzer *Analyzer) callsOnlyArguments(call *shimast.Node, calls *placeCalls) bool {
	callee := skipOuter(call.Expression())
	behaviour := analyzer.recursion.graph.ending()[analyzer.libraryCall(call)]

	return behaviour.callbacks == runsCallbacks && !analyzer.runsReplacedOperation(callee) &&
		(!calls.isOpen || analyzer.isMethodOfCollection(callee)) &&
		(!calls.onLibraryObject || !analyzer.namesLibraryMethod(call))
}

// takesShownArguments is takesKnownArguments with the question which functions are known.
func (analyzer *Analyzer) takesShownArguments(call *shimast.Node, isKnown func(argument *shimast.Node) bool) bool {
	signature := analyzer.checker.GetResolvedSignature(call)

	for position, argument := range call.Arguments() {
		if !analyzer.isKnownArgument(argument, analyzer.walksParameter(signature, position)) ||
			argument.Kind != shimast.KindSpreadElement && analyzer.typeMayBeCallable(
				analyzer.checker.GetTypeAtLocation(argument),
			) && !isKnown(argument) && analyzer.callsArgument(call, position) {
			return false
		}
	}

	return true
}

// callsArgument reports whether a function of the library can call an argument itself. One
// that keeps functions like every other value calls none, such as push, and the others call
// only what they declare as a function: String, JSON.stringify and console.error read what
// they get, and the call graph shows the members that run then.
func (analyzer *Analyzer) callsArgument(call *shimast.Node, position int) bool {
	name := analyzer.libraryCall(call)
	if name == "" {
		return true
	}

	if analyzer.recursion.graph.ending()[name].callbacks == keepsCallbacks {
		return false
	}

	declared := analyzer.declaredParameter(analyzer.checker.GetResolvedSignature(call), position)

	return declared == nil || analyzer.declaresFunction(declared)
}

// declaresFunction reports whether a type names a function. The types any and unknown, and a
// type variable without a limit, take every value and name none.
func (analyzer *Analyzer) declaresFunction(declared *shimchecker.Type) bool {
	switch {
	case declared.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags:
		limit := analyzer.checker.GetBaseConstraintOfType(declared)

		return limit != nil && limit != declared && analyzer.declaresFunction(limit)
	case declared.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(declared.Types(), analyzer.declaresFunction)
	case saysNothing(declared):
		return false
	default:
		return analyzer.typeMayBeCallable(declared) ||
			declared.Symbol() != nil && declared.Symbol().Name() == functionTypeName
	}
}

// isKnownArgument is takesKnownArguments for one argument, whose elements the library reads
// when it isWalked.
func (analyzer *Analyzer) isKnownArgument(argument *shimast.Node, isWalked bool) bool {
	if argument.Kind == shimast.KindSpreadElement {
		return analyzer.iteratesKnown(argument.Expression())
	}

	return !isWalked || !analyzer.isReadArgument(argument) || analyzer.iteratesKnown(argument)
}

// iteratesKnown reports whether taking the elements of a value runs no code of the project.
func (analyzer *Analyzer) iteratesKnown(expression *shimast.Node) bool {
	return analyzer.iteratesPlainly(expression) || analyzer.stepsPlainly(expression) ||
		analyzer.givesListIterator(expression)
}

// isKnownFunction reports whether an argument is a function that is written there, one that
// a name of the project always stands for, or one of the platform such as Number.
func (analyzer *Analyzer) isKnownFunction(argument *shimast.Node) bool {
	inner := skipOuter(argument)

	return analyzer.isFunctionOfProject(inner) ||
		inner.Kind == shimast.KindIdentifier && analyzer.isPlatformName(inner)
}

// isFunctionOfProject reports whether an expression is a function that is written there, or
// a name that always stands for one function of the project.
func (analyzer *Analyzer) isFunctionOfProject(expression *shimast.Node) bool {
	inner := skipOuter(expression)
	if isFunctionExpression(inner) {
		return true
	}

	if inner.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(inner)

	return symbol != nil && analyzer.functionOfSymbol(symbol) != nil
}

// isWrittenIn reports whether a function is an argument of a call: whoever searches the call
// reads it there.
func isWrittenIn(call, function *shimast.Node) bool {
	isFunction := func(argument *shimast.Node) bool { return skipOuter(argument) == function }

	return (call.Kind == shimast.KindCallExpression || call.Kind == shimast.KindNewExpression) &&
		slices.ContainsFunc(call.Arguments(), isFunction)
}
