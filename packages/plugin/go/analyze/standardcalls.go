package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
		objectConstructor: {assignMethod, "defineProperty", "defineProperties", "setPrototypeOf"},
		reflectNamespace:  {setMethod, "defineProperty", "deleteProperty", "setPrototypeOf"},
	}
}

// The methods of the standard library that store or write.
const (
	assignMethod         = "assign"
	setMethod            = "set"
	addMethod            = "add"
	insertMethod         = "getOrInsert"
	insertComputedMethod = "getOrInsertComputed"
	groupByMethod        = "groupBy"
)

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
	arrayConstructor  = "ArrayConstructor"
	dateConstructor   = "DateConstructor"
	jsonObject        = "JSON"
	mapConstructor    = "MapConstructor"
	numberConstructor = "NumberConstructor"
	proxyConstructor  = "ProxyConstructor"
	objectTypeName    = "Object"
	stringTypeName    = "String"
	weakMapTypeName   = "WeakMap"
)

// collections are the collections of the standard library.
func collections() []string { return []string{mapTypeName, setTypeName, weakMapTypeName, "WeakSet"} }

// readingOwners are the objects and classes of the standard library whose
// functions neither change nor store the objects they get: they read them, or
// give them back in their result. The functions of any other object count as
// code whose body is not visible.
func readingOwners() []string {
	return []string{
		"Array", arrayConstructor, "AsyncGenerator", "AsyncIterator", "BigInt", "BigIntConstructor", "Boolean",
		"Console", "Date", dateConstructor, "Error", "ErrorConstructor", "Generator", "Iterator", "IteratorObject",
		jsonObject, mapTypeName, readonlyMapTypeName, mapConstructor, mathObject, numberObject, numberConstructor,
		objectTypeName, objectConstructor, promiseTypeName, "PromiseConstructor", "PromiseLike", reflectNamespace,
		"RegExp", setTypeName, readonlySetTypeName, stringTypeName, "StringConstructor", "Symbol",
		"SymbolConstructor", weakMapTypeName, "WeakRef", "WeakSet",
	}
}

// readingFunctions are the global functions of the standard library that only
// read what they get; structuredClone copies it.
func readingFunctions() []string {
	return []string{
		"structuredClone", "isNaN", "isFinite", "parseInt", "parseFloat", stringTypeName, "Number", "Boolean",
	}
}

// standardFunction is a function of the standard library: the object, class
// or namespace it belongs to, or "" for a global function, and its name.
type standardFunction struct {
	owner string
	name  string
}

func standardFunctionOf(declaration *shimast.Node) standardFunction {
	function := standardFunction{owner: "", name: nameOfMember(declaration)}

	for current := declaration.Parent; current != nil; current = current.Parent {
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

	switch {
	case node.Kind == shimast.KindNewExpression && function.owner != proxyConstructor,
		function.owner == mathObject, function.owner == numberConstructor:
		return
	case slices.Contains(firstArgumentWriters()[function.owner], function.name):
		walker.writesFirstArgument(node)
	case function.owner == "FinalizationRegistry":
		walker.registersValue(node, callee, function.name)
	case slices.Contains(collections(), function.owner) && slices.Contains(collectionWriters(), function.name):
		walker.writesCollection(node, callee, function.name)
	case isReading(function):
		walker.readsArguments(node, callee)
	default:
		walker.outsideCall(node)
	}
}

// isReading reports whether a function of the standard library belongs to
// those that neither change nor store what they get.
func isReading(function standardFunction) bool {
	return !changesByName(function) && (slices.Contains(readingOwners(), function.owner) ||
		function.owner == "" && slices.Contains(readingFunctions(), function.name))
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
		arrayConstructor:    {"from"},
		objectConstructor:   {groupByMethod},
		mapConstructor:      {groupByMethod},
		stringTypeName:      {"replace", "replaceAll"},
		jsonObject:          {"parse", "stringify"},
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

// writesFirstArgument handles Object.assign and the functions like it.
func (walker *ownershipWalker) writesFirstArgument(node *shimast.Node) {
	walker.unanalysedCall()

	arguments := node.Arguments()
	if len(arguments) == settings.EmptyLength || arguments[settings.FirstElement].Kind == shimast.KindSpreadElement {
		return
	}

	target := arguments[settings.FirstElement]
	walker.writtenThrough(target)

	for _, argument := range arguments[singleArgument:] {
		if argument.Kind == shimast.KindSpreadElement {
			argument = argument.Expression()
		}

		walker.storedIn(argument, target, nodeText(walker.file, target), nil)
	}
}

// writesCollection handles the methods that change a Map, a Set and their
// weak forms.
func (walker *ownershipWalker) writesCollection(node, callee *shimast.Node, method string) {
	if callee.Kind != shimast.KindPropertyAccessExpression {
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
	if callee.Kind != shimast.KindPropertyAccessExpression ||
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
	if !slices.Contains(settlingCallees(), nodeText(walker.file, calleeOf(call))) ||
		len(call.Arguments()) != singleArgument || !walker.analyzer.declaredInStandardLibrary(call) {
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
		if !first.lent[left].changes() {
			calleeName = second.calleeName
		}

		for right := range second.lent {
			walker.lentPair(together, calleeName, &first.lent[left], &second.lent[right])
		}
	}
}

// settlingCallees are the functions that settle when every promise of an
// array has settled.
func settlingCallees() []string { return []string{"Promise.all", "Promise.allSettled"} }
