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
	assignMethod = "assign"
	setMethod    = "set"
	addMethod    = "add"
)

// collectionWriters are the methods that change a collection of the standard
// library; set and add store their arguments in it.
func collectionWriters() []string { return []string{setMethod, addMethod, "delete", "clear"} }

// The constructors and types of the standard library several rules name.
const (
	dateConstructor   = "DateConstructor"
	mapConstructor    = "MapConstructor"
	numberConstructor = "NumberConstructor"
	proxyConstructor  = "ProxyConstructor"
	stringTypeName    = "String"
)

// collections are the collections of the standard library.
func collections() []string { return []string{mapTypeName, setTypeName, "WeakMap", "WeakSet"} }

// readingOwners are the objects and classes of the standard library whose
// functions neither change nor store the objects they get: they read them, or
// give them back in their result. The functions of any other object count as
// code whose body is not visible.
func readingOwners() []string {
	return []string{
		"Array", "ArrayConstructor", "AsyncGenerator", "AsyncIterator", "BigInt", "BigIntConstructor", "Boolean",
		"Console", "Date", dateConstructor, "Error", "ErrorConstructor", "Generator", "Iterator", "IteratorObject",
		"JSON", mapTypeName, readonlyMapTypeName, mapConstructor, mathObject, numberObject, numberConstructor,
		"Object", objectConstructor, promiseTypeName, "PromiseConstructor", "PromiseLike", reflectNamespace, "RegExp",
		setTypeName, readonlySetTypeName, stringTypeName, "StringConstructor", "Symbol", "SymbolConstructor", "WeakMap",
		"WeakRef", "WeakSet",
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
	case slices.Contains(readingOwners(), function.owner),
		function.owner == "" && slices.Contains(readingFunctions(), function.name):
		walker.readsArguments(node, callee)
	default:
		walker.outsideCall(node)
	}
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

		walker.storedIn(argument, target, nodeText(walker.file, target))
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

	if method != setMethod && method != addMethod {
		return
	}

	for _, argument := range node.Arguments() {
		walker.storedIn(argument, collection, nodeText(walker.file, collection))
	}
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
		walker.storedIn(arguments[singleArgument], registry, nodeText(walker.file, registry))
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
	if walker.summary != nil || !slices.Contains(settlingCallees(), nodeText(walker.file, calleeOf(node))) ||
		len(node.Arguments()) != singleArgument {
		return
	}

	literal := skipOuter(node.Arguments()[settings.FirstElement])
	if literal.Kind != shimast.KindArrayLiteralExpression {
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

func (walker *ownershipWalker) startedCalls(literal *shimast.Node) []startedCall {
	var calls []startedCall

	for _, element := range literal.Elements() {
		call := skipOuter(element)
		if call.Kind != shimast.KindCallExpression {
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
