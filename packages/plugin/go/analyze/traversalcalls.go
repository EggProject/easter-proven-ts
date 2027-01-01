package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callTraversals are the iterables that a call or a new reads to the end. The
// code of a library is not read, so every iterable that it gets counts as read,
// and only what ECMAScript itself states is excepted.
func (analyzer *Analyzer) callTraversals(file *shimast.SourceFile, call *shimast.Node) []*traversal {
	return append(analyzer.hiddenTraversals(file, call), analyzer.shownTraversals(file, call)...)
}

// shownTraversals are the arguments of a call that it reads, and the object of a method that it names.
func (analyzer *Analyzer) shownTraversals(file *shimast.SourceFile, call *shimast.Node) []*traversal {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil ||
		!analyzer.isProjectFile(sourceFileOf(signature.Declaration())) {
		return analyzer.libraryTraversals(file, call, signature)
	}

	if analyzer.runsLibraryAsValue(call, signature.Declaration()) {
		return analyzer.argumentTraversals(file, call, nil)
	}

	return nil
}

// libraryTraversals is callTraversals for a function that the project does not declare.
func (analyzer *Analyzer) libraryTraversals(
	file *shimast.SourceFile, call *shimast.Node, signature *shimchecker.Signature,
) []*traversal {
	callee := skipOuter(call.Expression())
	isStandard := analyzer.callsStandardLibrary(call)

	if !isStandard && analyzer.isUndecidedCall(call) {
		return nil
	}

	if function := analyzer.functionPassed(call, callee); function != nil && isStandard {
		return analyzer.passedTraversals(file, call, function)
	}

	arguments := analyzer.argumentTraversals(file, call, signature)

	if !isStandard || !isMemberAccess(callee) || call.Kind != shimast.KindCallExpression {
		return arguments
	}

	name, _ := analyzer.accessedName(callee)
	if isLazy(name, analyzer.checker.GetTypeAtLocation(call)) {
		return analyzer.derivedTraversal(file, call, callee)
	}

	return append(analyzer.receiverTraversal(file, call, callee), arguments...)
}

// runsLibraryAsValue reports whether a call of a function that only a type of the project
// describes can run a function of the library, as in const collect: Collect = Array.from.
func (analyzer *Analyzer) runsLibraryAsValue(call, declaration *shimast.Node) bool {
	if shimast.IsFunctionLike(declaration) && declaration.Body() != nil || isClass(declaration) {
		return false
	}

	library, isKnown := analyzer.libraryAtPlace(call)

	return !isKnown && !analyzer.isUndecidedCall(call) || len(library) > settings.EmptyLength
}

// calledWithArguments follows the name of a called function in a message.
const calledWithArguments = "(...)"

// argumentTraversals are the arguments of a call or a new that it reads to the end.
func (analyzer *Analyzer) argumentTraversals(
	file *shimast.SourceFile,
	call *shimast.Node,
	signature *shimchecker.Signature,
) []*traversal {
	what := callText(file, call)

	var found []*traversal

	method := analyzer.standardMethod(call)

	for position, argument := range call.Arguments() {
		if !analyzer.walksArgument(call, position, signature) {
			continue
		}

		read := traversalOf(argument, argument, what)
		read.whole = call
		read.code = otherFunctions(call.Arguments(), argument)
		read.waits = method == "fromAsync"
		found = append(found, read)
	}

	return found
}

// walksArgument reports whether a call reads the elements of an argument, or can do it. concat asks its
// argument once for the length and never for an iterator, so what the argument gets meanwhile is not read
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.concat).
func (analyzer *Analyzer) walksArgument(call *shimast.Node, position int, signature *shimchecker.Signature) bool {
	argument := call.Arguments()[position]
	method := analyzer.standardMethod(call)
	isRead := analyzer.isReadArgument(argument)

	if signature == nil || !analyzer.callsStandardLibrary(call) {
		return isRead
	}

	return method != concatMethod &&
		(analyzer.walksParameter(signature, position) || analyzer.canWalkUnknown(call, position)) &&
		(isRead || analyzer.hidesIterator(argument))
}

// callText is the text of a call in a message.
func callText(file *shimast.SourceFile, call *shimast.Node) string {
	text := nodeText(file, skipOuter(call.Expression())) + calledWithArguments
	if call.Kind == shimast.KindNewExpression {
		return "new " + text
	}

	return "the call " + text
}

// passedTraversals are the arguments that call, apply or Reflect.apply hands on to a function of
// the library which reads them to the end. When they are not written there, the call itself
// stands for them, because nothing says that they end.
func (analyzer *Analyzer) passedTraversals(file *shimast.SourceFile, call, function *shimast.Node) []*traversal {
	if !analyzer.isOfPlatform(function) {
		return nil
	}

	var found []*traversal

	what := callText(file, call)

	arguments, isKnown := analyzer.argumentsPassed(call)
	if !isKnown && analyzer.walksAny(function, settings.FirstArgument) {
		found = append(found, traversalOf(call, function, what))
	}

	for position, argument := range arguments {
		if analyzer.walksAny(function, position) && analyzer.mayHaveIterator(argument) {
			read := traversalOf(argument, argument, what)
			read.whole, read.code = call, otherFunctions(arguments, argument)
			found = append(found, read)
		}
	}

	return found
}

// isOfPlatform reports whether the platform declares the type of a function.
func (analyzer *Analyzer) isOfPlatform(function *shimast.Node) bool {
	symbol := analyzer.checker.GetTypeAtLocation(function).Symbol()

	return symbol != nil && isPlatformSymbol(symbol)
}

// mayHaveIterator reports whether an argument that is no spread has elements, or can have them.
func (analyzer *Analyzer) mayHaveIterator(argument *shimast.Node) bool {
	return analyzer.isReadArgument(argument) || analyzer.hidesIterator(argument)
}

// argumentsPassed are the arguments that call, apply or Reflect.apply hands on, or none and false.
// Whether the program can replace call is a question of the proof that calls end.
func (analyzer *Analyzer) argumentsPassed(call *shimast.Node) ([]*shimast.Node, bool) {
	arguments, isKnown := analyzer.argumentsGiven(call)
	if !isKnown && accessedName(skipOuter(call.Expression())).Text() == callMethod {
		arguments, isKnown = behindThis(call.Arguments())
	}

	if !isKnown {
		return nil, false
	}

	return arguments, true
}

// functionPassed is the function in front of call or apply, or the first argument of
// Reflect.apply, or nil for another call.
func (analyzer *Analyzer) functionPassed(call, callee *shimast.Node) *shimast.Node {
	switch {
	case callee.Kind != shimast.KindPropertyAccessExpression:
		return nil
	case analyzer.reflects(callee) && len(call.Arguments()) != settings.EmptyLength:
		return call.Arguments()[settings.FirstArgument]
	case analyzer.mayRunReceiver(call, callee, callMethod, applyMethod):
		return callee.Expression()
	default:
		return nil
	}
}

// standardMethod is the name of the method of the standard library that a call or a
// new names, or "".
func (analyzer *Analyzer) standardMethod(call *shimast.Node) string {
	name := accessedName(skipOuter(call.Expression()))
	if name == nil || !analyzer.callsStandardLibrary(call) {
		return ""
	}

	return name.Text()
}

// isReadArgument reports whether a call can read the elements of an argument: an iterable, or an object with
// keys, which the methods that compare sets read
// (https://tc39.es/ecma262/multipage/keyed-collections.html#sec-getsetrecord). A spread is a traversal of
// its own.
func (analyzer *Analyzer) isReadArgument(argument *shimast.Node) bool {
	return argument.Kind != shimast.KindSpreadElement && (analyzer.isIterable(argument) ||
		analyzer.hasMethod(analyzer.checker.GetTypeAtLocation(argument), keysMethod))
}

// hasMethod reports whether a type, or the limit of a type variable, or a part of a union has a member with
// a name.
func (analyzer *Analyzer) hasMethod(current *shimchecker.Type, name string) bool {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	return current != nil && slices.ContainsFunc(unionMembers(current), func(member *shimchecker.Type) bool {
		return analyzer.checker.GetPropertyOfType(member, name) != nil
	})
}

// hidesIterator reports whether an argument can have an iterator that its type does not say:
// any, unknown and ArrayLike. A written object has the type of its members.
func (analyzer *Analyzer) hidesIterator(argument *shimast.Node) bool {
	if argument.Kind == shimast.KindSpreadElement {
		return false
	}

	current := analyzer.checker.GetTypeAtLocation(argument)

	return current == nil || slices.ContainsFunc(unionMembers(current), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags || isArrayLikeOfLibrary(member)
	})
}

// isArrayLikeOfLibrary reports whether a type is ArrayLike, which says that a value has a length and
// elements, and nothing about an iterator.
func isArrayLikeOfLibrary(current *shimchecker.Type) bool {
	const arrayLikeName = "ArrayLike"

	symbol := current.Symbol()

	return symbol != nil && symbol.Name() == arrayLikeName && len(symbol.Declarations()) > settings.EmptyLength &&
		isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement]))
}

// givesArrayLike reports whether a call that reads a value by its length when it has no iterator gets
// one whose type is ArrayLike, or ArrayLike and lists.
func (analyzer *Analyzer) givesArrayLike(value *shimast.Node, current *shimchecker.Type) bool {
	place := wholeChoice(value)
	if place.Parent.Kind != shimast.KindCallExpression ||
		!analyzer.takesArrayLike(place.Parent, slices.Index(place.Parent.Arguments(), place)) {
		return false
	}

	parts := analyzer.constituentsOf(current)

	return parts != nil && !slices.ContainsFunc(parts, func(part *shimchecker.Type) bool {
		return !isArrayLikeOfLibrary(part) && analyzer.collectionOf(part) == noCollection
	})
}

// takesArrayLike reports whether a call is Array.from, or the same function of a typed array, and the
// argument is the one whose elements it takes: by the iterator, or without one by the length, which it
// reads once (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.from).
func (analyzer *Analyzer) takesArrayLike(call *shimast.Node, position int) bool {
	callee := skipOuter(call.Expression())
	if position != settings.FirstArgument || call.Kind != shimast.KindCallExpression ||
		analyzer.standardMethod(call) != fromMethod {
		return false
	}

	object := skipOuter(callee.Expression())

	return object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object) &&
		slices.Contains(append(typedArrays(), arrayTypeName), object.Text())
}

// isUndecidedCall reports whether the proof that calls end reports a call already,
// because the code that it runs is not known.
func (analyzer *Analyzer) isUndecidedCall(call *shimast.Node) bool {
	if analyzer.recursion == nil {
		return false
	}

	calls := analyzer.recursion.graph.calls[call]

	return calls != nil && calls.isUndecided
}

// walksParameter reports whether a function of the standard library declares that it
// reads the elements of an argument: its parameter is an iterable, an iterator, a
// list, an object with keys, or a pattern of such values. A parameter of the type
// any, unknown or of a type variable takes every value and promises no such thing.
func (analyzer *Analyzer) walksParameter(signature *shimchecker.Signature, position int) bool {
	declared := analyzer.declaredParameter(signature, position)

	return declared == nil || analyzer.isWalked(declared)
}

// canWalkUnknown reports whether a call gives a value of the type any to a function of which one
// form reads the elements of this argument: such a value fits every form, and the one that the
// checker takes says nothing about the value.
func (analyzer *Analyzer) canWalkUnknown(call *shimast.Node, position int) bool {
	current := analyzer.checker.GetTypeAtLocation(call.Arguments()[position])
	if current == nil || current.Flags()&shimchecker.TypeFlagsAny == noFlags {
		return false
	}

	return analyzer.walksAny(call.Expression(), position)
}

// walksAny reports whether one of the forms of a function reads the elements of an argument.
func (analyzer *Analyzer) walksAny(function *shimast.Node, position int) bool {
	current := analyzer.checker.GetTypeAtLocation(function)
	forms := slices.Concat(
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindCall),
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindConstruct),
	)

	return slices.ContainsFunc(forms, func(form *shimchecker.Signature) bool {
		return analyzer.walksParameter(form, position)
	})
}

// declaredParameter is the type that a function declares for an argument, or nil when it
// declares none.
func (analyzer *Analyzer) declaredParameter(signature *shimchecker.Signature, position int) *shimchecker.Type {
	if signature == nil || signature.Declaration() == nil {
		return nil
	}

	parameters := slices.DeleteFunc(slices.Clone(signature.Declaration().Parameters()),
		func(parameter *shimast.Node) bool { return isNameOrText(parameter.Name(), thisKeyword) })
	if len(parameters) == settings.EmptyLength {
		return nil
	}

	parameter := parameters[min(position, len(parameters)-singleArgument)]
	if parameter.Type() == nil {
		return nil
	}

	declared := analyzer.checker.GetTypeFromTypeNode(parameter.Type())
	if parameter.AsParameterDeclaration().DotDotDotToken != nil {
		declared = analyzer.checker.GetIndexTypeOfType(declared, analyzer.checker.GetNumberType())
	}

	return declared
}

// isWalked reports whether a type names a value that has elements or keys.
func (analyzer *Analyzer) isWalked(declared *shimchecker.Type) bool {
	switch {
	case declared == nil:
		return true
	case declared.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags:
		limit := analyzer.checker.GetBaseConstraintOfType(declared)

		return limit != nil && limit != declared && analyzer.isWalked(limit)
	case declared.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(declared.Types(), analyzer.isWalked)
	case declared.Flags()&shimchecker.TypeFlagsObject == noFlags || analyzer.isCallableType(declared):
		// A function has a length too, and nobody reads its elements.
		return false
	default:
		return analyzer.hasIterator(declared) ||
			slices.ContainsFunc([]string{lengthProperty, keysMethod, nextName}, func(name string) bool {
				return analyzer.checker.GetPropertyOfType(declared, name) != nil
			})
	}
}

// otherFunctions are the arguments of a call that it can run between two
// elements of one of them.
func otherFunctions(arguments []*shimast.Node, read *shimast.Node) []*shimast.Node {
	var functions []*shimast.Node

	for _, argument := range arguments {
		if argument != read && !isPrimitiveLiteral(argument) {
			functions = append(functions, argument)
		}
	}

	return functions
}

// isPrimitiveLiteral reports whether an expression is a written number, text or
// boolean, or null.
func isPrimitiveLiteral(expression *shimast.Node) bool {
	switch skipOuter(expression).Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword, shimast.KindBigIntLiteral:
		return true
	default:
		return false
	}
}

// isLazy reports whether a method only returns another iterator and reads
// nothing before that one is read.
func isLazy(name string, returned *shimchecker.Type) bool {
	if returned == nil {
		return false
	}

	members := presentMembers(returned)

	return len(members) > settings.EmptyLength && all(members, func(member *shimchecker.Type) bool {
		return member.Symbol() != nil && member.Symbol().Name() == iteratorTypeName
	}) && slices.Contains([]string{mapMethod, filterMethod, takeMethod, "drop", flatMapMethod, fromMethod}, name)
}

// derivedTraversal says which iterators have to end because one step of an
// iterator that is made from them can read them to the end: filter and flatMap
// skip every element that gives none, and drop skips a number of them. A step of
// map and of take reads one element.
func (analyzer *Analyzer) derivedTraversal(file *shimast.SourceFile, call, callee *shimast.Node) []*traversal {
	name, _ := analyzer.accessedName(callee)
	arguments := call.Arguments()

	isBounded := name == "drop" && analyzer.isFiniteLimit(arguments)
	if name == mapMethod || name == takeMethod || name == fromMethod || isBounded {
		return nil
	}

	read := traversalOf(callee.Expression(), callee.Expression(), "one step of "+nodeText(file, call))
	read.whole, read.code = call, arguments

	return []*traversal{read}
}

// receiverTraversal is the traversal of a method that reads its object: forEach
// of a Set and a Map, and the methods of an iterator that give a value. The
// methods of an array read its length once and end.
func (analyzer *Analyzer) receiverTraversal(file *shimast.SourceFile, call, callee *shimast.Node) []*traversal {
	receiver := callee.Expression()
	current := analyzer.checker.GetTypeAtLocation(receiver)

	if !analyzer.readsReceiver(callee, current) {
		return nil
	}

	read := traversalOf(receiver, receiver, callText(file, call))
	read.whole, read.code = call, call.Arguments()

	if slices.Contains(analyzer.collectionsOf(current), keyedCollection) {
		analyzer.addCallback(read, call.Arguments(), current)
	}

	return []*traversal{read}
}

// readsReceiver reports whether a method reads its object, whose type is given, to the end. An iterator has the
// method next. Of everything else only forEach reads on while the callback runs.
func (analyzer *Analyzer) readsReceiver(callee *shimast.Node, current *shimchecker.Type) bool {
	if !analyzer.isIterable(callee.Expression()) {
		return false
	}

	name, isNameOrText := analyzer.accessedName(callee)
	if analyzer.hasMethod(current, nextName) {
		return !isNameOrText || !takesOneStep(name)
	}

	return (name == forEachMethod || !isNameOrText && analyzer.canNameForEach(callee)) &&
		!analyzer.hasPlaces(current) && analyzer.readsWhileCalling(current)
}

// canNameForEach reports whether a key in brackets that is no single name can be the one of forEach.
func (analyzer *Analyzer) canNameForEach(callee *shimast.Node) bool {
	names, areKnown := analyzer.namesOfKey(callee.AsElementAccessExpression().ArgumentExpression)

	return !areKnown || names[forEachMethod]
}

// readsWhileCalling reports whether forEach of a type can read an element that its callback adds. The one of a
// list and of a typed array asks for the length once
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.foreach). The interface that
// declares the method says which one it is, also for a class of the project that extends the one of the
// library, for a value that can be undefined and for one of several kinds.
func (analyzer *Analyzer) readsWhileCalling(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	return current != nil && slices.ContainsFunc(presentMembers(current), func(member *shimchecker.Type) bool {
		method := analyzer.checker.GetPropertyOfType(member, forEachMethod)

		return method != nil && slices.ContainsFunc(method.Declarations(), func(declaration *shimast.Node) bool {
			owner := declaration.Parent.Symbol()
			kind := collectionOfLibrary(owner)

			return kind != listCollection && kind != fixedCollection &&
				!slices.Contains([]string{arrayTypeName, readonlyArrayTypeName}, owner.Name())
		})
	})
}

// addCallback adds what the function that forEach of a Set or a Map runs gets: the element,
// its key and the collection itself, in this order.
func (analyzer *Analyzer) addCallback(read *traversal, given []*shimast.Node, current *shimchecker.Type) {
	const collectionPosition = 2

	if len(given) == settings.EmptyLength {
		return
	}

	callback := skipOuter(given[settings.FirstArgument])
	if !isFunctionExpression(callback) {
		read.isShared = analyzer.canGetCollection(callback)

		return
	}

	parameters := callback.Parameters()
	read.keys = append(read.keys, keyParameters(parameters, analyzer.keyPlaceOf(current, forEachMethod))...)

	read.isShared = getsAllArguments(callback)

	if len(parameters) <= collectionPosition {
		return
	}

	if held := parameters[collectionPosition]; held.Name().Kind != shimast.KindIdentifier ||
		analyzer.assignsParameter(held) {
		read.isShared = true
	} else {
		read.values = []*shimast.Node{held}
	}
}

// keyParameters are the names of the parameters of a callback of forEach that get a key.
func keyParameters(parameters []*shimast.Node, place keyPlace) []*shimast.Node {
	const keyPosition = 1

	var names []*shimast.Node

	for position, parameter := range parameters {
		if place != noKey && position == keyPosition || place == bothPartsAreKeys && position < keyPosition {
			names = append(names, parameter.Name())
		}
	}

	return names
}

// canGetCollection reports whether a function that is written somewhere else can read the
// collection that forEach gives it after the element and its key.
func (analyzer *Analyzer) canGetCollection(callback *shimast.Node) bool {
	const argumentsBeforeCollection = 2

	if symbol := analyzer.namedVariable(callback); symbol != nil {
		if function := analyzer.functionOfSymbol(symbol); function != nil {
			return len(function.Parameters()) > argumentsBeforeCollection || getsAllArguments(function) ||
				mentionsArguments(function)
		}
	}

	name := accessedName(callback)

	return name == nil || !analyzer.isGlobalLibrary(name) || !slices.Contains(readingAllArguments(), name.Text())
}

// elementTraversal is the traversal of an iterable that stands between the tags
// of JSX.
func (analyzer *Analyzer) elementTraversal(file *shimast.SourceFile, node *shimast.Node) []*traversal {
	child := node.Expression()
	if child == nil || node.Parent.Kind == shimast.KindJsxAttribute || !analyzer.isIterable(child) {
		return nil
	}

	return []*traversal{traversalOf(child, child, "the element that holds "+nodeText(file, child))}
}

// isIterable reports whether an expression can have an iterator and is no text.
func (analyzer *Analyzer) isIterable(expression *shimast.Node) bool {
	return analyzer.hasIterator(analyzer.checker.GetTypeAtLocation(expression))
}

func (analyzer *Analyzer) hasIterator(current *shimchecker.Type) bool {
	if current == nil {
		return false
	}

	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(current.Types(), analyzer.hasIterator)
	}

	if isPrimitiveType(current) {
		return false
	}

	for _, name := range []string{"iterator", "asyncIterator"} {
		if analyzer.checker.GetPropertyOfType(
			current, shimchecker.Checker_getPropertyNameForKnownSymbolName(analyzer.checker, name),
		) != nil {
			return true
		}
	}

	return false
}
