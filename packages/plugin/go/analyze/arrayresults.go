package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The arguments of with and of toSpliced that say where an element goes, and not what it is.
const (
	skippedByWith      = 1
	skippedByToSpliced = 2
)

// takenFromArray is the type of what a method of an array returns, or nil when it is not
// known.
func (prover *prover) takenFromArray(call *shimast.Node, container *shape, method string) *shape {
	switch {
	case slices.Contains(takingMethods(), method):
		return prover.chosenElement(call, container)
	case slices.Contains(sameListMethods(), method):
		return container
	case slices.Contains(partMethods(), method):
		return prover.analyzer.newList(prover.chosenElement(call, container))
	case slices.Contains([]string{valuesMethod, entriesMethod}, method):
		return prover.analyzer.iteratedList(container, method)
	case method == mapMethod:
		return prover.newListOrNil(prover.resultOfCallback(call))
	case method == flatMapMethod:
		return prover.newListOrNil(prover.flatElement(prover.resultOfCallback(call)))
	case method == flatMethod && len(call.Arguments()) == settings.EmptyLength:
		return prover.newListOrNil(prover.flatElement(container.element()))
	default:
		return prover.joinedList(call, container, method)
	}
}

// iteratedList is the type of what values or entries of an array gives.
func (analyzer *Analyzer) iteratedList(container *shape, method string) *shape {
	if method == valuesMethod {
		return arrayShape(container.element())
	}

	position := analyzer.keywordShape(shimast.KindNumberKeyword)

	return arrayShape(newShape(shapeTuple, container.name, position, container.element()))
}

// chosenElement is the type of an element that a method of an array returns. A callback such
// as (row): row is Loose also says that it is a Loose, and one that speaks of another
// parameter says nothing of the element.
func (prover *prover) chosenElement(call *shimast.Node, container *shape) *shape {
	guard := prover.callbackOf(call)
	if guard == nil {
		return container.element()
	}

	predicate := predicateOf(guard.signature)
	if predicate == nil || predicate.AsTypePredicateNode().Type == nil || firstParameter(guard.signature) == nil ||
		!namesParameter(predicate.AsTypePredicateNode().ParameterName, firstParameter(guard.signature)) {
		return container.element()
	}

	return prover.analyzer.whole(func() *shape {
		return prover.analyzer.intersectionOf([]*shape{
			container.element(), prover.analyzer.shapeWithin(guard.scope, predicate.AsTypePredicateNode().Type),
		})
	})
}

// callbackOf is the function that a method such as map gets, or nil.
func (prover *prover) callbackOf(call *shimast.Node) *shape {
	if len(call.Arguments()) == settings.EmptyLength {
		return nil
	}

	callback := prover.objectType(call.Arguments()[settings.FirstElement])
	if callback == nil || callback.kind != shapeFunction || len(callback.members) > settings.EmptyLength ||
		callback.signature == nil || isClassLike(callback.signature) {
		return nil
	}

	return callback
}

// resultOfCallback is what the function that a method such as map gets returns, or nil.
func (prover *prover) resultOfCallback(call *shimast.Node) *shape {
	callback := prover.callbackOf(call)
	if callback == nil {
		return nil
	}

	result, known := prover.analyzer.resultWhenCalled(callback)
	if !known {
		return nil
	}

	return result
}

func (prover *prover) newListOrNil(element *shape) *shape {
	if element == nil {
		return nil
	}

	return prover.analyzer.newList(element)
}

// newList is the type of a new array that no annotation describes. TypeScript drops the
// conditions of its numbers and texts: [...prices] is a number[], and no other name of it
// relies on them. An object in it is still the one of the list that it comes from.
func (analyzer *Analyzer) newList(element *shape) *shape {
	return arrayShape(analyzer.withoutPrimitiveConditions(element))
}

// withoutPrimitiveConditions is the type that TypeScript infers for what is put into something
// new: the numbers and the texts in it have no condition any more.
func (analyzer *Analyzer) withoutPrimitiveConditions(element *shape) *shape {
	members := flattened(element)
	for index, member := range members {
		if member.kind == shapeScalar && member.contract.Predicate != nil {
			members[index] = analyzer.primitiveShape(member.contract.Primitive)
		}
	}

	return analyzer.unionOf(members)
}

// primitiveShape is number, string or boolean.
func (analyzer *Analyzer) primitiveShape(name string) *shape {
	switch name {
	case settings.NumberName:
		return analyzer.keywordShape(shimast.KindNumberKeyword)
	case settings.StringName:
		return analyzer.keywordShape(shimast.KindStringKeyword)
	default:
		return analyzer.keywordShape(shimast.KindBooleanKeyword)
	}
}

// flatElement is what an array method that joins arrays puts into its result for a value:
// the elements of an array, and any other value itself.
func (prover *prover) flatElement(added *shape) *shape {
	if added == nil {
		return nil
	}

	var elements []*shape

	for _, member := range flattened(added) {
		switch {
		case member.kind == shapeArray || member.kind == shapeTuple:
			elements = append(elements, prover.analyzer.elementOf(member))
		case member.unresolved && !member.contractFree:
			return nil
		default:
			elements = append(elements, member)
		}
	}

	return prover.analyzer.unionOf(elements)
}

// joinedList is an array of the elements of an array and of what a method adds to them, or
// nil for a method that is not known.
func (prover *prover) joinedList(call *shimast.Node, container *shape, method string) *shape {
	skipped, found := map[string]int{
		concatMethod: settings.EmptyLength, withMethod: skippedByWith, toSplicedMethod: skippedByToSpliced,
	}[method]
	if !found || slices.ContainsFunc(call.Arguments(), isSpread) {
		return nil
	}

	elements := []*shape{container.element()}

	for _, argument := range call.Arguments()[min(skipped, len(call.Arguments())):] {
		added := prover.addedElement(argument, method)
		if added == nil {
			return nil
		}

		elements = prover.analyzer.appendAlike(elements, added)
	}

	return prover.analyzer.newList(prover.analyzer.unionOf(elements))
}

// addedElement is the type of what an argument of such a method adds to the elements.
func (prover *prover) addedElement(argument *shimast.Node, method string) *shape {
	switch {
	case method != concatMethod:
		return prover.partType(argument)
	case prover.analyzer.isNewEmpty(argument):
		return prover.analyzer.unionOf(nil)
	default:
		return prover.flatElement(prover.partType(argument))
	}
}

// takingMethods are the methods of an array that return one of its elements.
func takingMethods() []string {
	return []string{atMethod, findMethod, findLastMethod, popMethod, shiftMethod}
}

// partMethods are the methods of an array that return a new array of its elements.
func partMethods() []string {
	return []string{
		filterMethod, sliceMethod, spliceMethod, toReversedMethod, toSortedMethod,
	}
}

// sameListMethods are the methods of an array that return the array itself.
func sameListMethods() []string {
	return []string{reverseMethod, sortMethod, fillMethod, copyWithinMethod}
}
