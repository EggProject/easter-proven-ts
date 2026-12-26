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
func (analyzer *Analyzer) callTraversals(file *shimast.SourceFile, call *shimast.Node) []traversal {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature != nil && signature.Declaration() != nil &&
		analyzer.isProjectFile(sourceFileOf(signature.Declaration())) {
		return nil
	}

	callee := skipOuter(call.Expression())
	name := accessedName(callee)
	isStandard := analyzer.callsStandardLibrary(call)

	if !isStandard && analyzer.isUndecidedCall(call) {
		return nil
	}

	var found []traversal

	if isStandard && name != nil && call.Kind == shimast.KindCallExpression {
		if isLazy(name.Text(), analyzer.checker.GetTypeAtLocation(call)) {
			return analyzer.derivedTraversal(file, call, callee)
		}

		found = append(found, analyzer.receiverTraversal(file, call, callee)...)
	}

	what := "the call " + nodeText(file, callee) + "(...)"
	if call.Kind == shimast.KindNewExpression {
		what = "new " + nodeText(file, callee) + "(...)"
	}

	for position, argument := range call.Arguments() {
		if argument.Kind == shimast.KindSpreadElement || !analyzer.isIterable(argument) &&
			!(isStandard && name != nil && slices.Contains(setComparisons(), name.Text())) ||
			isStandard && !analyzer.walksParameter(signature, position) {
			continue
		}

		read := traversalOf(argument, argument, what)
		read.whole = call
		read.code = otherFunctions(call.Arguments(), argument)
		read.waits = isStandard && name != nil && name.Text() == "fromAsync"
		found = append(found, read)
	}

	return found
}

// isUndecidedCall reports whether the proof that calls end reports a call already,
// because the code that it runs is not known.
func (analyzer *Analyzer) isUndecidedCall(call *shimast.Node) bool {
	return analyzer.recursion != nil && slices.ContainsFunc(
		analyzer.recursion.graph.undecided, func(other undecidedCall) bool { return other.site == call },
	)
}

// walksParameter reports whether a function of the standard library declares that it
// reads the elements of an argument: its parameter is an iterable, an iterator, a
// list, an object with keys, or a pattern of such values. A parameter of the type
// any, unknown or of a type variable takes every value and promises no such thing.
func (analyzer *Analyzer) walksParameter(signature *shimchecker.Signature, position int) bool {
	declared := analyzer.declaredParameter(signature, position)

	return declared == nil || analyzer.isWalked(declared)
}

// declaredParameter is the type that a function declares for an argument, or nil when it
// declares none.
func (analyzer *Analyzer) declaredParameter(signature *shimchecker.Signature, position int) *shimchecker.Type {
	if signature == nil || signature.Declaration() == nil {
		return nil
	}

	parameters := slices.DeleteFunc(slices.Clone(signature.Declaration().Parameters()),
		func(parameter *shimast.Node) bool { return parameter.Name().Text() == "this" })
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
	case declared.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return false
	default:
		return analyzer.hasIterator(declared) || analyzer.checker.GetPropertyOfType(declared, lengthProperty) != nil ||
			analyzer.checker.GetPropertyOfType(declared, "keys") != nil ||
			analyzer.checker.GetPropertyOfType(declared, "next") != nil
	}
}

// setComparisons are the methods of a Set that read the keys of another value,
// whose type is no iterable.
func setComparisons() []string {
	return []string{
		"union", "intersection", "difference", "symmetricDifference", "isSubsetOf", "isSupersetOf", "isDisjointFrom",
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
	if returned == nil || returned.Symbol() == nil || returned.Symbol().Name() != "IteratorObject" {
		return false
	}

	return slices.Contains([]string{"map", filterMethod, "take", "drop", "flatMap", "from"}, name)
}

// derivedTraversal says which iterators have to end because one step of an
// iterator that is made from them can read them to the end: filter and flatMap
// skip every element that gives none, and drop skips a number of them. A step of
// map and of take reads one element.
func (analyzer *Analyzer) derivedTraversal(file *shimast.SourceFile, call, callee *shimast.Node) []traversal {
	name := accessedName(callee).Text()
	arguments := call.Arguments()

	isBounded := name == "drop" && len(arguments) == singleArgument &&
		skipOuter(arguments[settings.FirstArgument]).Kind == shimast.KindNumericLiteral
	if name == "map" || name == "take" || name == "from" || isBounded {
		return nil
	}

	read := traversalOf(callee.Expression(), callee.Expression(), "one step of "+nodeText(file, call))
	read.whole, read.code = call, arguments

	return []traversal{read}
}

// receiverTraversal is the traversal of a method that reads its object: forEach
// of a Set and a Map, and the methods of an iterator that give a value. The
// methods of an array read its length once and end.
func (analyzer *Analyzer) receiverTraversal(file *shimast.SourceFile, call, callee *shimast.Node) []traversal {
	receiver := callee.Expression()
	name := accessedName(callee).Text()
	current := analyzer.checker.GetTypeAtLocation(receiver)
	kind := analyzer.collectionOf(current)
	isIterator := kind == noCollection && analyzer.isIterable(receiver) &&
		slices.Contains([]string{forEachMethod, "toArray", "reduce", "some", "every", "find"}, name)

	if !isIterator && (kind != keyedCollection || name != forEachMethod) {
		return nil
	}

	read := traversalOf(receiver, receiver, "the call "+nodeText(file, callee)+"(...)")
	read.whole, read.code = call, call.Arguments()

	if kind != keyedCollection || len(call.Arguments()) == settings.EmptyLength {
		return []traversal{read}
	}

	callback := skipOuter(call.Arguments()[settings.FirstArgument])
	if !isFunctionExpression(callback) {
		return []traversal{read}
	}

	_, read.values = parametersOfForEach(callback, isMapType(current))

	return []traversal{read}
}

// parametersOfForEach are the names of the parameters that stand for the key,
// and the parameters that stand for the collection: a Set gives its element
// twice, a Map its value and its key, and both give themselves at last.
func parametersOfForEach(callback *shimast.Node, isMap bool) (keys, values []*shimast.Node) {
	const (
		keyPosition        = 1
		collectionPosition = 2
	)

	for position, parameter := range callback.Parameters() {
		switch {
		case parameter.AsParameterDeclaration().DotDotDotToken != nil:
		case position == collectionPosition:
			values = append(values, parameter)
		case position == keyPosition || !isMap:
			keys = append(keys, parameter.Name())
		default:
		}
	}

	return keys, values
}

// elementTraversal is the traversal of an iterable that stands between the tags
// of JSX.
func (analyzer *Analyzer) elementTraversal(file *shimast.SourceFile, node *shimast.Node) []traversal {
	child := node.Expression()
	if child == nil || node.Parent.Kind == shimast.KindJsxAttribute || !analyzer.isIterable(child) {
		return nil
	}

	return []traversal{traversalOf(child, child, "the element that holds "+nodeText(file, child))}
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

// isMapType reports whether a type is a Map of the standard library.
func isMapType(current *shimchecker.Type) bool {
	return current != nil && current.Symbol() != nil &&
		slices.Contains([]string{"Map", "ReadonlyMap"}, current.Symbol().Name())
}
