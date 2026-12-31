package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// noteHanded records the values that a call gives to code which is no function of the library:
// the arguments, and what stands in the literals among them. What a function of the library
// writes is known (changesObjects).
func (found *structures) noteHanded(call *shimast.Node) {
	analyzer := found.analyzer
	if analyzer.declaredInStandardLibrary(call) || calleeOf(call).Kind == shimast.KindSuperKeyword {
		return
	}

	waiting := slices.Clone(call.Arguments())
	for index := settings.FirstElement; index < len(waiting); index++ {
		value := skipOuter(waiting[index])

		switch {
		case value.Kind == shimast.KindArrayLiteralExpression:
			waiting = append(waiting, value.Elements()...)
		case value.Kind == shimast.KindObjectLiteralExpression:
			waiting = append(waiting, valuesInLiteral(value)...)
		case isSpread(value):
			waiting = append(waiting, value.Expression())
		case !analyzer.isPrimitive(value) && !shimast.IsFunctionLike(value):
			found.index.handed = append(found.index.handed, value)
		default:
		}
	}
}

// valuesInLiteral are the values that an object literal gives its members.
func valuesInLiteral(literal *shimast.Node) []*shimast.Node {
	var values []*shimast.Node

	for _, property := range literal.Properties() {
		if value := assignedInLiteral(property); value != nil {
			values = append(values, value)
		} else if property.Kind == shimast.KindSpreadAssignment {
			values = append(values, property.Expression())
		}
	}

	return values
}

// isHandedBefore reports whether the call that declares a parameter can give its value, or a part
// of it, to code from outside of the program before a walk begins at a place. That code can close a
// cycle in it, and the check at the entry was before.
func (found *structures) isHandedBefore(place, declaration *shimast.Node) bool {
	function := outerFunction(declaration)

	return slices.ContainsFunc(found.givenOutside(), func(value *shimast.Node) bool {
		return found.runsBefore(value, place, function) && found.isPartOf(value, place)
	})
}

// givenOutside are the values that calls give to code from outside. Every walk of the program
// asks for them, and most programs give away few.
func (found *structures) givenOutside() []*shimast.Node {
	index := found.partsIndex()
	if index.givenOutside == nil {
		index.givenOutside = slices.DeleteFunc(slices.Clone(index.handed), func(value *shimast.Node) bool {
			return !found.reachesOutside(value)
		})
	}

	return index.givenOutside
}

// runsBefore reports whether a value stands in front of a place in a function, or in other code
// that the function runs.
func (found *structures) runsBefore(value, place, function *shimast.Node) bool {
	around := outerFunction(value)
	if around == function && outerFunction(place) == function {
		return value.Pos() < place.Pos() || !isMadeInEveryRound(value, place)
	}

	return around != nil && found.givingRunBy(function)[around]
}

// givingRunBy are the functions that give a value to code from outside, of those that a function runs.
// Every walk in the function asks for each of these values, so the answer for all of them is kept: with
// one search of the graph for each value, 1,000 files needed 38,000 searches.
func (found *structures) givingRunBy(function *shimast.Node) map[*shimast.Node]bool {
	index := found.partsIndex()

	giving, isKnown := index.givingRunBy[function]
	if isKnown {
		return giving
	}

	giving = map[*shimast.Node]bool{}
	reached := found.reachedBy([]*shimast.Node{function})

	for _, value := range found.givenOutside() {
		if around := outerFunction(value); reached[around] {
			giving[around] = true
		}
	}

	index.givingRunBy[function] = giving

	return giving
}

// reachesOutside reports whether the call around an argument can run code from outside.
func (found *structures) reachesOutside(argument *shimast.Node) bool {
	call := argument.Parent
	for !isCallKind(call.Kind) {
		call = call.Parent
	}

	if found.analyzer.callsKnownParameter(call) {
		return false
	}

	called := found.analyzer.objectsOf(calleeOf(call))

	return len(called) == settings.EmptyLength || slices.ContainsFunc(called, (*entity).isGiven)
}

// isPartOf reports whether a value can be that of a place, or a part of it.
func (found *structures) isPartOf(value, place *shimast.Node) bool {
	for {
		if found.analyzer.canMeet(value, place) {
			return true
		}

		if !isMemberAccess(value) {
			return false
		}

		value = skipOuter(value.Expression())
	}
}
