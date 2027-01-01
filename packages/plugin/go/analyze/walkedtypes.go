package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// walkedType is the type of what a loop gets from a value at each step, or nil.
func (analyzer *Analyzer) walkedType(expression *shimast.Node) *shape {
	if walked := analyzer.steppedType(expression); walked != nil {
		return walked
	}

	declared := analyzer.writtenType(expression)
	if entry := entryType(declared); entry != nil {
		return entry
	}

	if element := analyzer.elementType(declared); element != nil {
		return element
	}

	named := skipOuter(expression)

	list := analyzer.copyNamed(named)
	if list == named {
		return analyzer.typePutTogether(list)
	}

	// Two lists can each be made of the two before, so the ways to the first one double.
	question := typeQuestion{symbol: analyzer.valueSymbol(named), about: constantSteps}

	return analyzer.writtenTypes.answer(question, func() *shape { return analyzer.typePutTogether(list) })
}

// typePutTogether is the type of the elements of a list that is made of others, or nil.
func (analyzer *Analyzer) typePutTogether(list *shimast.Node) *shape {
	if types := analyzer.typesPutTogether(list); len(types) > settings.EmptyLength {
		return analyzer.eitherShape(types, sameShape)
	}

	return nil
}

// copyNamed is the list that a constant without a type of its own names, such as
// const copy = [...items], and every other expression itself. Only a list that is written
// before counts, so the search ends for const list = [...list], too.
func (analyzer *Analyzer) copyNamed(list *shimast.Node) *shimast.Node {
	if list.Kind != shimast.KindIdentifier {
		return list
	}

	initializer := constantInitializer(analyzer.valueSymbol(list))
	if initializer != nil && sourceFileOf(initializer) == sourceFileOf(list) && initializer.End() < list.Pos() {
		return skipOuter(initializer)
	}

	return list
}

func sameShape(declared *shape) *shape { return declared }

// typesPutTogether are the types of the elements of a list that is made of others:
// [...first, item], first.concat(second), Array.from(first). A type is nil where no
// annotation shows it, and there is none for what makes no list of others.
func (analyzer *Analyzer) typesPutTogether(list *shimast.Node) []*shape {
	switch list.Kind {
	case shimast.KindArrayLiteralExpression:
		types := make([]*shape, settings.EmptyLength, len(list.Elements()))
		for _, element := range list.Elements() {
			if isSpread(element) {
				types = append(types, analyzer.walkedType(element.Expression()))
			} else {
				types = append(types, analyzer.writtenType(element))
			}
		}

		return types
	case shimast.KindCallExpression:
		return analyzer.typesCopied(list)
	default:
		return nil
	}
}

func (analyzer *Analyzer) typesCopied(call *shimast.Node) []*shape {
	callee := skipOuter(call.Expression())
	if !isMemberAccess(callee) || !analyzer.callsStandardLibrary(call) ||
		slices.ContainsFunc(call.Arguments(), isSpread) {
		return nil
	}

	var copied []*shimast.Node

	switch method, _ := analyzer.accessedName(callee); {
	case method == concatMethod:
		copied = append(copied, callee.Expression())
	case method != fromMethod || len(call.Arguments()) != singleArgument:
		return nil
	default:
	}

	copied = append(copied, call.Arguments()...)

	types := make([]*shape, settings.EmptyLength, len(copied))
	for _, list := range copied {
		types = append(types, analyzer.walkedType(list))
	}

	return types
}

// entryType is the type of the entries of a Map, [key, value], or nil.
func entryType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	if inner, _ := optionalInner(declared); inner.kind == shapeMap {
		return newShape(shapeTuple, inner.name, inner.members[keyMember], inner.members[valueMember])
	}

	return nil
}

// steppedType is the type of the values that a function of the project gives one after
// the other: Generator<Item, void>. The first type argument of every iterable of the
// standard library is the type of its values, and the second one is the type of what it
// gives at its end.
func (analyzer *Analyzer) steppedType(expression *shimast.Node) *shape {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindCallExpression {
		return nil
	}

	declaration := analyzer.projectCallee(expression)
	if declaration == nil {
		return nil
	}

	returned := declaration.Type()
	if !analyzer.isStepped(returned) {
		return nil
	}

	arguments := returned.TypeArguments()
	if len(arguments) > singleArgument && !analyzer.givesNoObject(arguments[singleArgument]) {
		return nil
	}

	return analyzer.shapeOf(arguments[settings.FirstElement])
}

// isStepped reports whether a type is one of steppedTypes with its type arguments.
func (analyzer *Analyzer) isStepped(typeNode *shimast.Node) bool {
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference || typeNode.TypeArguments() == nil {
		return false
	}

	symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName)

	return symbol != nil && slices.Contains(steppedTypes(), symbol.Name()) &&
		isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement]))
}

// givesNoObject reports whether a value of a type is never an object.
func (analyzer *Analyzer) givesNoObject(typeNode *shimast.Node) bool {
	return slices.Contains([]shimast.Kind{
		shimast.KindVoidKeyword, shimast.KindUndefinedKeyword, shimast.KindNeverKeyword,
	}, typeNode.Kind) || holdsNoObject(analyzer.shapeOf(typeNode))
}

// steppedTypes are the types of the standard library that a loop steps through.
func steppedTypes() []string {
	return []string{
		asyncGeneratorTypeName, asyncIterableName, asyncIterableIteratorName, generatorTypeName, iterableName,
		iterableIteratorName, iteratorTypeName,
	}
}

// copiedType is the type of the list that a method of an array, a Map or a Set makes of
// what is in it, or nil for another method. What a loop gets from an iterator, it gets
// from a list of the same values.
func (analyzer *Analyzer) copiedType(container *shape, method string) *shape {
	values := analyzer.elementType(container)
	if inMap := mapValueType(container); inMap != nil {
		values = inMap
	}

	switch {
	case values == nil:
		return nil
	case method == entriesMethod:
		// The first part is a key: only the second one shows an object of an array.
		if entry := entryType(container); entry != nil {
			return arrayShape(entry)
		}

		return arrayShape(newShape(shapeTuple, method, anythingShape(), values))
	case method == valuesMethod || mapValueType(container) == nil && slices.Contains(listMethods(), method):
		return arrayShape(values)
	default:
		return nil
	}
}

// makesSeparate reports whether a call makes an object that shares nothing with what it
// was made from: a clone, or a new array whose elements are no objects.
func (analyzer *Analyzer) makesSeparate(node *shimast.Node) bool {
	if node.Kind != shimast.KindCallExpression || analyzer.namesClone(node) {
		return node.Kind == shimast.KindCallExpression
	}

	callee := calleeOf(node)

	if !isMemberAccess(callee) || !analyzer.isArrayLikeNode(callee.Expression()) {
		return false
	}

	method, named := analyzer.accessedName(callee)

	return named && slices.Contains(newListMethods(), method) &&
		analyzer.callsStandardLibrary(node) && !analyzer.holdsReferences(node)
}

// newListMethods are the methods of an array that give a new one.
func newListMethods() []string {
	return []string{filterMethod, mapMethod, sliceMethod, concatMethod, toSortedMethod, toReversedMethod, spliceMethod}
}

// listMethods are the methods of an array that give a list of its elements.
func listMethods() []string {
	return []string{
		filterMethod, sliceMethod, toSortedMethod, toReversedMethod, spliceMethod, sortMethod, reverseMethod,
	}
}
