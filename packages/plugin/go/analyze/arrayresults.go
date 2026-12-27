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
	case slices.Contains(partMethods(), method):
		return arrayShape(prover.chosenElement(call, container))
	case method == mapMethod:
		return arrayOrNil(prover.resultOfCallback(call))
	case method == flatMapMethod:
		return arrayOrNil(prover.flatElement(prover.resultOfCallback(call)))
	case method == flatMethod && len(call.Arguments()) == settings.EmptyLength:
		return arrayOrNil(prover.flatElement(container.element()))
	default:
		return prover.joinedList(call, container, method)
	}
}

// chosenElement is the type of an element that a method of an array returns. A callback such
// as (row): row is Loose also says that it is a Loose.
func (prover *prover) chosenElement(call *shimast.Node, container *shape) *shape {
	guard := prover.callbackOf(call)
	if guard == nil {
		return container.element()
	}

	predicate := predicateOf(guard.signature)
	if predicate == nil || predicate.AsTypePredicateNode().Type == nil {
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

	result, known := prover.analyzer.functionResult(callback)
	if !known {
		return nil
	}

	return result
}

func arrayOrNil(element *shape) *shape {
	if element == nil {
		return nil
	}

	return arrayShape(element)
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
		added := prover.partType(argument)
		if method == concatMethod {
			added = prover.flatElement(added)
		}

		if added == nil {
			return nil
		}

		elements = prover.analyzer.appendAlike(elements, added)
	}

	return arrayShape(prover.analyzer.unionOf(elements))
}

// takingMethods are the methods of an array that return one of its elements.
func takingMethods() []string {
	return []string{"at", findMethod, findLastMethod, popMethod, shiftMethod}
}

// partMethods are the methods of an array that return an array, or an iterator,
// of its elements.
func partMethods() []string {
	return []string{
		filterMethod, reverseMethod, sliceMethod, sortMethod, spliceMethod, "toReversed", toSortedMethod, valuesMethod,
	}
}
