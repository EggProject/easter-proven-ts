package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A Map gives a list back that was put into it: get is followed to what it gives. Every other way to the
// values of a Map is not followed, and counts as a change.

// mapWith is the Map into which a call puts a list, or nil: new Map([["a", list]]) or map.set("a", list).
func (found *structures) mapWith(call *shimast.Node) *shimast.Node {
	if found.isNewMap(call) {
		return call
	}

	if !isMethodCall(call, setMethod) {
		return nil
	}

	object := skipOuter(skipOuter(call.Expression()).Expression())

	symbol := found.analyzer.namedVariable(object)
	if !isDeclaredOnce(symbol) || !isConstant(symbol) || !found.isNewMap(symbol.ValueDeclaration().Initializer()) {
		return nil
	}

	return object
}

func (found *structures) isNewMap(value *shimast.Node) bool {
	return value != nil && skipOuter(value).Kind == shimast.KindNewExpression &&
		found.isLibraryObject(skipOuter(value).Expression(), mapTypeName)
}

// intoMap follows a list that goes into a Map: a new one, or that of a variable.
func (search *listSearch) intoMap(holder *shimast.Node) {
	if holder.Kind == shimast.KindIdentifier && !search.staysInPlace {
		search.variableOfMap(holder, search.found.analyzer.valueSymbol(holder))
	} else {
		search.inMap(holder)
	}
}

// inMap follows a list that a Map holds to every place that reads it there.
func (search *listSearch) inMap(place *shimast.Node) {
	place = withOuter(place)

	switch parent := place.Parent; {
	case search.staysInPlace:
		search.stop(place, changesPartList)
	case parent.Kind == shimast.KindVariableDeclaration && parent.Name().Kind == shimast.KindIdentifier &&
		isConstantDeclaration(parent):
		search.variableOfMap(place, parent.Symbol())
	case parent.Kind == shimast.KindPropertyAccessExpression:
		search.memberOfMap(place, parent)
	case parent.Kind == shimast.KindExpressionStatement:
	default:
		search.stop(place, changesPartList)
	}
}

func (search *listSearch) variableOfMap(place *shimast.Node, symbol *shimast.Symbol) {
	if search.keepers[symbol] {
		return
	}

	search.keepers[symbol] = true

	places, isKnown := search.placesOfKeeper(symbol)
	if !isKnown {
		search.stop(place, changesPartList)

		return
	}

	for _, mention := range usesAmong(places) {
		search.inMap(mention)
	}
}

// memberOfMap judges a member of a Map.
func (search *listSearch) memberOfMap(place, access *shimast.Node) {
	name, call := access.Name().Text(), listedCallOf(access)

	switch {
	case name == "size" && !isWriteTarget(access):
	case call == nil:
		search.stop(place, changesPartList)
	case name == getMethod:
		search.use(call)
	case name == setMethod:
		// It gives the Map itself.
		search.inMap(call)
	case slices.Contains([]string{hasMethod, "delete", "clear"}, name):
	default:
		search.stop(place, changesPartList)
	}
}
