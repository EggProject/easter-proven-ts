package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The objects of the standard library whose functions write their first
// argument.
const (
	objectConstructor = "ObjectConstructor"
	reflectNamespace  = "Reflect"
)

// firstArgumentWriters are the functions of the standard library that write
// their first argument, by the object they belong to: each stores what the
// arguments after the first hold in it (ECMAScript, Properties of the Object
// Constructor and The Reflect Object).
func firstArgumentWriters() map[string][]string {
	return map[string][]string{
		objectConstructor: {assignMethod, definePropertyMethod, definePropertiesMethod, setterOfPrototype},
		reflectNamespace:  {setMethod, definePropertyMethod, deletePropertyMethod, setterOfPrototype},
	}
}

// The types of the standard library that give their values one after the other.
const (
	asyncGeneratorTypeName = "AsyncGenerator"
	iterableName           = "Iterable"
	arrayLikeName          = "ArrayLike"
	generatorTypeName      = "Generator"
	iteratorTypeName       = "IteratorObject"
	iteratorConstructor    = "IteratorConstructor"
	disposableStack        = "DisposableStack"
	asyncDisposableStack   = "AsyncDisposableStack"
	// iteratorSteps are the methods that run the code of a generator.
	iteratorSteps = "next return throw"
)

// The methods of the standard library that store or write.
const (
	assignMethod         = "assign"
	setMethod            = "set"
	addMethod            = "add"
	insertMethod         = "getOrInsert"
	insertComputedMethod = "getOrInsertComputed"
	groupByMethod        = "groupBy"
	// preciseSumMethod is Math.sumPrecise, which goes through its argument with an iterator.
	preciseSumMethod = "sumPrecise"
)

// matchMethod is a method of a text that takes a regular expression.
const matchMethod = "match"

// collectionStores are the methods of a collection of the standard library
// that store their arguments in it.
func collectionStores() []string { return []string{setMethod, addMethod, insertMethod} }

// collectionWriters are the methods that change a collection of the standard
// library.
func collectionWriters() []string {
	return append(collectionStores(), insertComputedMethod, "delete", "clear")
}

// The constructors and types of the standard library several rules name.
const (
	arrayConstructor      = "ArrayConstructor"
	dateConstructor       = "DateConstructor"
	jsonObject            = "JSON"
	cloneFunction         = "structuredClone"
	mapConstructor        = "MapConstructor"
	numberConstructor     = "NumberConstructor"
	proxyConstructor      = "ProxyConstructor"
	promiseConstructor    = "PromiseConstructor"
	promiseLikeName       = "PromiseLike"
	regularExpressionName = "RegExp"
	infinityName          = "Infinity"
	objectTypeName        = "Object"
	stringTypeName        = "String"
	booleanTypeName       = "Boolean"
	bigIntegerTypeName    = "BigInt"
	symbolTypeName        = "Symbol"
	functionTypeName      = "Function"
	weakMapTypeName       = "WeakMap"
	// finalizationRegistry holds its targets only weakly.
	finalizationRegistry = "FinalizationRegistry"
)

// collections are the collections of the standard library.
func collections() []string {
	return []string{mapTypeName, setTypeName, weakMapTypeName, weakSetTypeName}
}

// readingOwners are the objects and classes of the standard library whose
// functions neither change nor store the objects they get: they read them, or
// give them back in their result. The functions of any other object count as
// code whose body is not visible.
func readingOwners() []string {
	return append(nativeErrorConstructors(),
		"Array",
		arrayConstructor,
		asyncGeneratorTypeName,
		asyncIteratorTypeName,
		bigIntegerTypeName,
		"BigIntConstructor",
		booleanTypeName,
		consoleTypeName,
		dateObject,
		dateConstructor,
		"Error",
		errorConstructorName,
		generatorTypeName,
		iteratorClass,
		iteratorTypeName,
		jsonObject,
		mapTypeName,
		readonlyMapTypeName,
		mapConstructor,
		mathObject,
		numberObject,
		numberConstructor,
		objectTypeName,
		objectConstructor,
		promiseTypeName,
		promiseConstructor,
		promiseLikeName,
		reflectNamespace,
		regularExpressionName,
		setTypeName,
		readonlySetTypeName,
		stringTypeName,
		stringConstructorName,
		symbolTypeName,
		symbolConstructorName,
		weakMapTypeName,
		"WeakRef",
		weakSetTypeName,
	)
}

// nativeErrorConstructors make the kinds of errors besides Error itself. Like that one they only
// read the message and the options that they get
// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-nativeerror).
func nativeErrorConstructors() []string {
	return []string{
		"EvalErrorConstructor", "RangeErrorConstructor", "ReferenceErrorConstructor",
		"SyntaxErrorConstructor", "TypeErrorConstructor", "URIErrorConstructor",
	}
}

// readingFunctions are the global functions of the standard library that only
// read what they get; structuredClone copies it.
func readingFunctions() []string {
	return []string{
		cloneFunction,
		isNaNName,
		isFiniteName,
		"parseInt",
		"parseFloat",
		stringTypeName,
		numberObject,
		booleanTypeName,
	}
}

// copiesArgument reports whether a call is structuredClone(value): the result
// shares no object with the value (HTML Standard, StructuredSerializeInternal
// and StructuredDeserialize). With the option transfer it takes memory of the
// value over. The copy of a SharedArrayBuffer has the same memory, whose
// elements are unknown values everywhere. A variable with the type of the
// function can hold any other one, and the project can put its own function in
// the place of the global one.
func (analyzer *Analyzer) copiesArgument(node *shimast.Node) bool {
	return analyzer.namesClone(node) && analyzer.isLibraryName(skipOuter(node.Expression()))
}

// namesClone is copiesArgument without the question whether the project puts
// its own function in the place of structuredClone.
func (analyzer *Analyzer) namesClone(node *shimast.Node) bool {
	if node.Kind != shimast.KindCallExpression || len(node.Arguments()) != singleArgument ||
		isSpread(node.Arguments()[settings.FirstElement]) {
		return false
	}

	callee := skipOuter(node.Expression())

	return callee.Kind == shimast.KindIdentifier && callee.Text() == cloneFunction &&
		analyzer.declaredInStandardLibrary(node)
}

// standardFunction is a function of the standard library: the object, class
// or namespace it belongs to, or "" for a global function, and its name.
type standardFunction struct {
	owner string
	name  string
}

func standardFunctionOf(declaration *shimast.Node) standardFunction {
	function := standardFunction{owner: "", name: nameOfMember(declaration)}

	for current := declaration.Parent; current != nil && !isGlobalBlock(current); current = current.Parent {
		if (current.Kind == shimast.KindInterfaceDeclaration || current.Kind == shimast.KindModuleDeclaration) &&
			current.Name() != nil {
			function.owner = current.Name().Text()

			return function
		}
	}

	return function
}

// standardCall handles a call of a function of the standard library other
// than an array method, or a new object of one of its classes.
func (walker *ownershipWalker) standardCall(node, callee *shimast.Node) {
	function := standardFunctionOf(walker.analyzer.checker.GetResolvedSignature(node).Declaration())

	walker.runsForStandard(node, function)

	switch {
	case walker.analyzer.keepsNoArgument(node, function):
	case node.Kind == shimast.KindTaggedTemplateExpression && !isReading(function):
		// The first argument is a new array of texts, and no function of the library but
		// String.raw is made for it.
		walker.outsideCall(node)
	default:
		walker.standardArguments(node, callee, function)
	}
}

// standardArguments handles what a function of the library does with its arguments.
func (walker *ownershipWalker) standardArguments(node, callee *shimast.Node, function standardFunction) {
	switch {
	case slices.Contains(firstArgumentWriters()[function.owner], function.name):
		walker.writesArguments(node, function)
	case function.owner == finalizationRegistry:
		walker.registersValue(node, callee, function.name)
	case slices.Contains(collections(), function.owner) && slices.Contains(collectionWriters(), function.name):
		walker.writesCollection(node, callee, function.name)
	case isReading(function) && !resumesCode(function):
		walker.readsArguments(node, callee)
	default:
		walker.runsOutside(node, callee, function)
	}
}

// keepsNoArgument reports whether a call of the standard library leaves
// everything it gets as it is: a calculation, or an object that alone holds it.
func (analyzer *Analyzer) keepsNoArgument(node *shimast.Node, function standardFunction) bool {
	return function.owner == mathObject || function.owner == numberConstructor ||
		node.Kind == shimast.KindNewExpression && analyzer.holdsInItself(node, function)
}

// runsOutside handles a function of the library that is not described further.
func (walker *ownershipWalker) runsOutside(node, callee *shimast.Node, function standardFunction) {
	if slices.Contains(runningOwners(), function.owner) {
		// values.values().forEach(keep) gives keep the values of the iterator.
		walker.callbacks(node, walker.argumentHolders(node, callee))
	}

	walker.outsideCall(node)
}

// holdsInItself reports whether a new object of the standard library is the only
// thing that holds what its constructor gets: a collection, or an object that
// reads what it needs from its arguments. An object of any other class can give
// them to something that lives on, as a Proxy gives its target to its handler.
func (analyzer *Analyzer) holdsInItself(node *shimast.Node, function standardFunction) bool {
	if slices.Contains(readingConstructors(), function.owner) {
		return true
	}

	made := analyzer.checker.GetTypeAtLocation(node)

	return made != nil && made.Symbol() != nil && analyzer.declaredOutside(made.Symbol()) &&
		slices.Contains(readingClasses(), made.Symbol().Name())
}

// readingClasses are further classes of the standard library whose
// constructors copy what they need from their arguments, or hold them only in
// the new object: ECMAScript (TypedArray, ArrayBuffer, DataView, AggregateError),
// ECMA-402 (Intl), and the standards of URL, Fetch, File API, DOM and Encoding.
func readingClasses() []string {
	return append(
		typedArrays(),
		"ArrayBuffer",
		"SharedArrayBuffer",
		"DataView",
		"AggregateError",
		"EvalError",
		"URIError",
		"ReferenceError",
		"NumberFormat",
		"DateTimeFormat",
		"Collator",
		"PluralRules",
		"RelativeTimeFormat",
		"ListFormat",
		"DisplayNames",
		"Segmenter",
		"Locale",
		"DurationFormat",
		addressName,
		"URLSearchParams",
		headersName,
		"Request",
		"Response",
		"Blob",
		"File",
		formDataName,
		"TextEncoder",
		"TextDecoder",
		"Event",
		"CustomEvent",
		"DOMException",
		"AbortController",
	)
}

// runsForStandard handles the code of the project that a function of the
// standard library runs without getting it as a function.
func (walker *ownershipWalker) runsForStandard(node *shimast.Node, function standardFunction) {
	for _, run := range walker.analyzer.standardRunsOf(node, function) {
		walker.implicitly(run.object, run.functions, nodeText(walker.file, calleeOf(node)))
	}

	if callee := calleeOf(node); isMemberAccess(callee) && slices.Contains(runningOwners(), function.owner) {
		iterator := callee.Expression()
		walker.stepped(node, iterator)
		walker.implicitlyHeld(iterator, walker.containerHolders(iterator), walker.analyzer.ownSteps(iterator),
			nodeText(walker.file, callee))
	}

	if !iterates(node, function) {
		return
	}

	for _, argument := range walker.analyzer.givenObjects(node) {
		walker.stepped(node, argument)
	}
}

// givenObjects are the arguments of a call that are written each on its own and are no functions.
func (analyzer *Analyzer) givenObjects(node *shimast.Node) []*shimast.Node {
	return slices.DeleteFunc(slices.Clone(argumentsOf(node)), func(argument *shimast.Node) bool {
		return argument == nil || isSpread(argument) || analyzer.isCallable(argument)
	})
}

// standardRun are functions of the project that a function of the standard
// library can run for one object it gets.
type standardRun struct {
	object    *shimast.Node
	functions []memberFunction
}

// standardRunsOf are the getters, the setters, the iterators and the
// conversions a call of a function of the standard library can run.
func (analyzer *Analyzer) standardRunsOf(node *shimast.Node, function standardFunction) []standardRun {
	var runs []standardRun

	if callee := calleeOf(node); isArrayOwner(function.owner) && isMemberAccess(callee) &&
		convertsElements(function, len(argumentsOf(node))) {
		runs = append(runs, standardRun{
			object: callee.Expression(), functions: analyzer.elementConversions(callee.Expression()),
		})
	}

	for _, argument := range analyzer.givenObjects(node) {
		functions := analyzer.runForArgument(argument, node, function)
		// A function of Object reads no options: runForArgument has every getter that it runs.
		if function.owner != objectConstructor {
			functions = slices.Concat(functions, analyzer.optionAccessors(argument))
		}

		runs = append(runs, standardRun{object: argument, functions: functions})
	}

	return append(runs, analyzer.settersOf(node, function)...)
}

// settersOf are the functions that can stand behind the objects that a function of the standard
// library writes: every setter for one that sets a member. A definition, a deletion and a new
// prototype replace what is there without running it (ECMAScript, ValidateAndApplyPropertyDescriptor),
// so only a trap of a Proxy sees them.
func (analyzer *Analyzer) settersOf(node *shimast.Node, function standardFunction) []standardRun {
	if !slices.Contains(firstArgumentWriters()[function.owner], function.name) ||
		node.Kind == shimast.KindTaggedTemplateExpression {
		return nil
	}

	var runs []standardRun

	sets := function.name == assignMethod || function.name == setMethod

	for _, target := range writtenArguments(function, node.Arguments()).targets {
		functions := analyzer.everyAccessor(analyzer.checker.GetTypeAtLocation(target), setterMember)
		runs = append(runs, standardRun{object: target, functions: slices.DeleteFunc(functions,
			func(member memberFunction) bool { return !sets && !member.trap })})
	}

	return runs
}

// optionAccessors are the getters that a function of the standard library runs when it reads its
// options, as new Intl.NumberFormat("en", { get style() { ... } }) does (https://tc39.es/ecma262/#sec-getstringoption).
// The members of such a parameter may all be missing, or the library declares those that may not.
func (analyzer *Analyzer) optionAccessors(argument *shimast.Node) []memberFunction {
	wanted := analyzer.checker.GetContextualType(argument, noFlags)
	if wanted == nil || !analyzer.hasAccessors(analyzer.checker.GetTypeAtLocation(argument)) {
		return nil
	}

	options := analyzer.checker.GetPropertiesOfType(analyzer.checker.GetNonNullableType(wanted))
	if slices.ContainsFunc(options, func(option *shimast.Symbol) bool {
		return option.Flags()&shimast.SymbolFlagsOptional == noFlags && !inStandardLibrary(option)
	}) {
		return nil
	}

	var functions []memberFunction

	for _, option := range options {
		read := memberKey{name: option.Name(), kind: getterMember}
		functions = append(functions, analyzer.memberIndex().under(read)...)
	}

	return analyzer.gettersUnder(
		analyzer.checker.GetTypeAtLocation(argument), analyzer.gettersOfWritten(argument, functions))
}

// gettersUnder leaves out of some getters those of classes whose instances cannot stand under a type:
// a class with a size alone is no ReadonlySet.
func (analyzer *Analyzer) gettersUnder(seen *shimchecker.Type, functions []memberFunction) []memberFunction {
	index := analyzer.memberIndex()
	if index.moves || analyzer.isUntyped(seen) {
		return functions
	}

	return slices.DeleteFunc(functions, func(member memberFunction) bool {
		if member.declaration == nil || member.into != nil || member.object != nil || member.written ||
			index.reachesLibrary(member) {
			return false
		}

		class := classOfMember(member.declaration)

		return class != nil && !slices.ContainsFunc(append([]*shimast.Node{class}, index.subclasses[class]...),
			func(maker *shimast.Node) bool {
				made := analyzer.typeOfOwner(maker)

				return analyzer.fits(made, seen) || analyzer.isRetyped(made, seen)
			})
	})
}

// gettersOfWritten leaves out of some getters those that an argument cannot have because it is made
// in the call: an object literal has its own, and it and an object of the library have those that
// the project can put into an object of the library, which is their prototype.
func (analyzer *Analyzer) gettersOfWritten(argument *shimast.Node, functions []memberFunction) []memberFunction {
	made := skipOuter(argument)
	if !analyzer.hasLibraryPrototype(made) {
		return functions
	}

	index := analyzer.memberIndex()

	return slices.DeleteFunc(functions, func(member memberFunction) bool {
		return member.declaration != nil && member.declaration.Parent != made && !index.reachesLibrary(member)
	})
}

// hasLibraryPrototype reports whether an expression makes an object whose prototype is one of the
// library.
func (analyzer *Analyzer) hasLibraryPrototype(made *shimast.Node) bool {
	switch made.Kind {
	case shimast.KindObjectLiteralExpression:
		return !slices.ContainsFunc(made.Properties(), func(property *shimast.Node) bool {
			return nameOfMember(property) == prototypeName
		})
	case shimast.KindNewExpression:
		return analyzer.namesLibraryClass(analyzer.standsFor(made.Expression()))
	default:
		return false
	}
}

// runForArgument are the functions that a function of the standard library can
// run for one of its arguments.
func (analyzer *Analyzer) runForArgument(
	argument, node *shimast.Node, function standardFunction,
) []memberFunction {
	current := analyzer.checker.GetTypeAtLocation(argument)

	switch {
	case function.owner == jsonObject:
		return slices.Concat(analyzer.memberIndex().under(memberKey{name: toTextMethod, kind: calledMember}),
			analyzer.copiedAccessors(current))
	case iterates(node, function):
		return append(analyzer.constructorConversions(argument, node, function),
			analyzer.iterationFunctions(argument)...)
	case function.owner == objectConstructor &&
		slices.Contains([]string{assignMethod, entriesMethod, valuesMethod}, function.name):
		return analyzer.copiedAccessors(current)
	case function.owner == objectConstructor, function.owner == reflectNamespace, function.name == cloneFunction:
		return analyzer.everyAccessor(current, getterMember)
	case isArrayOwner(function.owner), convertsNothing(function):
		return nil
	default:
		return analyzer.conversionFunctions(argument)
	}
}

// constructorConversions are the functions that a constructor of the standard
// library runs to convert its argument to a number or a text.
func (analyzer *Analyzer) constructorConversions(
	argument, node *shimast.Node, function standardFunction,
) []memberFunction {
	if node.Kind != shimast.KindNewExpression || convertsNothing(function) {
		return nil
	}

	return analyzer.conversionFunctions(argument)
}

// elementConversions are the functions that converting the elements of an array
// to texts can run.
func (analyzer *Analyzer) elementConversions(array *shimast.Node) []memberFunction {
	var functions []memberFunction

	current := analyzer.checker.GetTypeAtLocation(array)
	if current == nil {
		return nil
	}

	for _, element := range analyzer.typeArguments(current) {
		functions = append(functions, analyzer.conversionsOf(element)...)
	}

	return functions
}

// isReading reports whether a function of the standard library belongs to
// those that neither change nor store what they get.
func isReading(function standardFunction) bool {
	return !changesByName(function) && (slices.Contains(readingOwners(), function.owner) ||
		function.owner == "" && slices.Contains(readingFunctions(), function.name))
}

// resumesCode reports whether a function gives its arguments to code of the
// project that the call does not show: the body of a generator gets what next
// is called with, and Reflect.apply runs any function.
func resumesCode(function standardFunction) bool {
	return slices.Contains(runningOwners(), function.owner) ||
		function.owner == reflectNamespace && !slices.Contains(reflectReaders(), function.name) &&
			!isFieldReader(function) && function.name != preventExtensionsMethod
}

// runsCallbacks reports whether a call calls a function of the standard
// library that gives the functions among its arguments values of the others:
// one that only reads what it gets, or one that stores what the function
// returns.
func (analyzer *Analyzer) runsCallbacks(call *shimast.Node) bool {
	if !analyzer.declaredInStandardLibrary(call) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())

	return isReading(function) ||
		function.name == insertComputedMethod && slices.Contains(collections(), function.owner)
}

// immediateCallers are the functions of the standard library, by owner, apart
// from the methods of arrays, that run the functions they get before they
// return and keep none of them.
func immediateCallers() map[string][]string {
	return map[string][]string{
		mapTypeName:         {forEachMethod, insertComputedMethod},
		weakMapTypeName:     {insertComputedMethod},
		setTypeName:         {forEachMethod},
		readonlyMapTypeName: {forEachMethod},
		readonlySetTypeName: {forEachMethod},
		arrayConstructor:    {fromMethod},
		objectConstructor:   {groupByMethod},
		mapConstructor:      {groupByMethod},
		stringTypeName:      {replaceMethod, replaceAllMethod},
		jsonObject:          {"parse", stringifyMethod},
	}
}

// runsBeforeReturn reports whether a call calls one of immediateCallers.
func (analyzer *Analyzer) runsBeforeReturn(call *shimast.Node) bool {
	if !analyzer.declaredInStandardLibrary(call) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())

	return slices.Contains(immediateCallers()[function.owner], function.name)
}

// writesArguments handles Object.assign and the functions like it.
func (walker *ownershipWalker) writesArguments(node *shimast.Node, function standardFunction) {
	walker.unanalysedCall()

	written := writtenArguments(function, node.Arguments())

	for _, target := range written.targets {
		walker.writtenThrough(target)

		for _, value := range written.values {
			walker.storedIn(spreadValue(value), target, nodeText(walker.file, target), nil)
		}
	}
}

// argumentWrite is what a function of firstArgumentWriters does with its
// arguments: it writes the targets, and stores the values there.
type argumentWrite struct {
	targets []*shimast.Node
	values  []*shimast.Node
}

// writtenArguments divides the arguments of such a function. Reflect.set
// stores its third argument, in the fourth one when there is one, which a
// setter behind the member gets.
func writtenArguments(function standardFunction, arguments []*shimast.Node) argumentWrite {
	if len(arguments) == settings.EmptyLength {
		return argumentWrite{targets: nil, values: nil}
	}

	if isSpread(arguments[settings.FirstElement]) {
		// The first element is written, and the others are stored in it.
		return argumentWrite{targets: arguments[:singleArgument], values: arguments}
	}

	written := argumentWrite{targets: arguments[:singleArgument], values: arguments[singleArgument:]}
	if function.owner != reflectNamespace || function.name != setMethod ||
		slices.ContainsFunc(written.values, isSpread) || len(arguments) <= descriptorPosition {
		return written
	}

	receivers := arguments[descriptorPosition+singleArgument:]

	return argumentWrite{
		targets: slices.Concat(written.targets, receivers),
		values:  arguments[descriptorPosition : descriptorPosition+singleArgument],
	}
}

// writesCollection handles the methods that change a Map, a Set and their
// weak forms.
func (walker *ownershipWalker) writesCollection(node, callee *shimast.Node, method string) {
	if !isMemberAccess(callee) {
		walker.outsideCall(node)

		return
	}

	collection := callee.Expression()
	walker.writtenThrough(collection)

	switch {
	case slices.Contains(collectionStores(), method):
		for index, argument := range node.Arguments() {
			walker.storedIn(argument, collection, nodeText(walker.file, collection),
				walker.analyzer.placedType(collection, index))
		}
	case method == insertComputedMethod:
		walker.storesComputed(node, collection)
	default:
	}
}

// storesComputed handles getOrInsertComputed: it stores the key, and what the
// function it runs returns.
func (walker *ownershipWalker) storesComputed(node, collection *shimast.Node) {
	walker.unanalysedCall()

	for index, argument := range node.Arguments() {
		if index == settings.FirstElement {
			walker.storedIn(argument, collection, nodeText(walker.file, collection),
				walker.analyzer.placedType(collection, index))
		}
	}

	walker.callbacks(node, walker.argumentHolders(node, skipOuter(node.Expression())))
}

// registersValue handles a method of a FinalizationRegistry: register stores
// the held value, its second argument, and holds the target and the token
// only weakly.
func (walker *ownershipWalker) registersValue(node, callee *shimast.Node, method string) {
	arguments := node.Arguments()
	if !isMemberAccess(callee) ||
		slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
			return argument.Kind == shimast.KindSpreadElement
		}) {
		walker.outsideCall(node)

		return
	}

	walker.unanalysedCall()

	if method == "register" && len(arguments) > singleArgument {
		registry := callee.Expression()
		walker.storedIn(arguments[singleArgument], registry, nodeText(walker.file, registry), nil)
	}
}

// readsArguments handles a function that only reads what it gets. It can run
// the functions among its arguments, and gives them values of the other
// arguments and of the object it is called on.
func (walker *ownershipWalker) readsArguments(node, callee *shimast.Node) {
	walker.unanalysedCall()

	if node.Kind == shimast.KindTaggedTemplateExpression {
		return
	}

	walker.callbacks(node, walker.argumentHolders(node, callee))
	walker.settledTogether(node)
}

// settledTogether reports two calls in the array Promise.all or
// Promise.allSettled gets that share a holder when one of them can change it:
// their parts after an await run in an order nobody knows.
func (walker *ownershipWalker) settledTogether(node *shimast.Node) {
	literal := walker.settledArray(node)
	if walker.summary != nil || literal == nil {
		return
	}

	calls := walker.startedCalls(literal)
	together := nodeText(walker.file, calleeOf(node))

	for first := range calls {
		for _, second := range calls[first+singleArgument:] {
			walker.startedPair(together, calls[first], second)
		}
	}
}

// startedCall is a call of a function of the project whose promise is an
// element of an array.
type startedCall struct {
	calleeName string
	lent       []lentArgument
}

// settledArray is the array written as the argument of Promise.all or
// Promise.allSettled, or nil for any other call.
func (walker *ownershipWalker) settledArray(call *shimast.Node) *shimast.Node {
	if len(call.Arguments()) != singleArgument || !walker.analyzer.settlesTogether(call) {
		return nil
	}

	literal := skipOuter(call.Arguments()[settings.FirstElement])
	if literal.Kind != shimast.KindArrayLiteralExpression {
		return nil
	}

	return literal
}

// startedCalls are the calls among the elements of an array, also those in an
// inner Promise.all, whose calls run together with the others.
func (walker *ownershipWalker) startedCalls(literal *shimast.Node) []startedCall {
	var calls []startedCall

	for _, element := range literal.Elements() {
		call := skipOuter(element)
		if call.Kind != shimast.KindCallExpression {
			continue
		}

		if inner := walker.settledArray(call); inner != nil {
			calls = append(calls, walker.startedCalls(inner)...)

			continue
		}

		if declaration := walker.analyzer.projectCallee(call); declaration != nil {
			calls = append(calls, startedCall{
				calleeName: nodeText(walker.file, calleeOf(call)),
				lent:       walker.lentTo(call, declaration, walker.analyzer.calledEffects(call, declaration)),
			})
		}
	}

	return calls
}

// startedPair reports the arguments of two calls that share a holder when one
// of the calls can change it.
func (walker *ownershipWalker) startedPair(together string, first, second startedCall) {
	for left := range first.lent {
		calleeName := first.calleeName
		if !walker.changes(&first.lent[left]) {
			calleeName = second.calleeName
		}

		for right := range second.lent {
			walker.lentPair(together, calleeName, &first.lent[left], &second.lent[right])
		}
	}
}

// settlesTogether reports whether a call settles when every promise of an array
// has settled: Promise.all or Promise.allSettled of the standard library,
// however the call is written.
func (analyzer *Analyzer) settlesTogether(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || !analyzer.declaredInStandardLibrary(call) {
		return false
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())

	return function.owner == promiseConstructor && (function.name == "all" || function.name == allSettledMethod)
}
