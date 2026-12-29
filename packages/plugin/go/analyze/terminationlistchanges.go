package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// changes records that a list can get and lose elements, because the search does not know
// what an operation on it does. Every form that no other function of the search recognises
// comes here: an unknown form is never taken for one that changes nothing.
func (found *growth) changes(list *shimast.Node) {
	found.enlarge(list)
	found.shorten(list)
}

// inUnknownCall records a call whose code or whose arguments the search does not know.
// Such code reaches no list that one variable alone holds, but the call itself can be an
// operation on this list.
func (found *growth) inUnknownCall(call, callee *shimast.Node) {
	found.unknown = true

	if !isMemberAccess(callee) {
		return
	}

	// A type such as { push(value: number): unknown } hides that the object is a list.
	isList := found.analyzer.isArrayLike(found.analyzer.presentType(callee.Expression()))
	if name := accessedName(callee); isList && name != nil && found.analyzer.callsStandardLibrary(call) &&
		!slices.Contains(methodsWithCallback(), name.Text()) {
		found.inMethod(call, callee.Expression(), name.Text())
	} else {
		found.changes(callee.Expression())
	}
}

// methodsWithCallback are the methods of a list that call a function which they get, most
// of them with the list itself as an argument.
func methodsWithCallback() []string {
	return append([]string{reduceMethod, reduceRightMethod, sortMethod, toSortedMethod}, callbackMethods()...)
}

// keepsEmptied reports whether it is proven that nothing in the loop adds an element to a
// list that every round takes one from: no operation enlarges it, and every write at a
// number stands where the list is proven to have this element already. Such a write puts
// an element into a list that is too short for it: ArrayDefineOwnProperty makes the length
// longer (https://tc39.es/ecma262/#sec-array-exotic-objects-defineownproperty-p-desc).
func (found *growth) keepsEmptied(list *shimast.Symbol) bool {
	return !found.enlarged[list] && !found.isAssigned(list) &&
		!slices.ContainsFunc(found.atNumber[list], func(target *shimast.Node) bool {
			return !found.analyzer.replacesElement(target, list)
		})
}
