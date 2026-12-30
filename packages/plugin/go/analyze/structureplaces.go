package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// takenByPlace are the elements that the rounds of a loop read one behind the other, without taking them
// out of the list: a for...of, or a number that rises up to the length. The elements that no round has
// read yet are then what the list of a stack is, as long as none of them goes back in front of the
// place that is read.
func (found *structures) takenByPlace(loop *shimast.Node) []*takenElement {
	var all []*takenElement

	for _, list := range found.shortenedLists(loop) {
		if !list.isByPlace || list.taken == nil || list.name.Kind != shimast.KindIdentifier ||
			list.taken.Name().Kind != shimast.KindIdentifier || found.getsOtherValues(list.taken.Symbol()) {
			continue
		}

		taken := &takenElement{
			list: list.name, variable: list.taken.Symbol(), place: nil, paths: nil, isByPlace: true,
		}

		if loop.Kind != shimast.KindForOfStatement {
			taken.place = statementIn(loop, list.taken)
		}

		all = append(all, taken)
	}

	return all
}

// statementIn is the statement of the body of a loop around a declaration, or nil.
func statementIn(loop, declaration *shimast.Node) *shimast.Node {
	statements := loop.Statement().AsBlock().Statements.Nodes

	return statements[slices.IndexFunc(statements, func(statement *shimast.Node) bool {
		return isInside(declaration, statement)
	})]
}

const movesInWalkedList = "can put an element that the loop has visited back into the list that it walks"

// movedElsewhere is filledElsewhere for the places that put elements which the list has at other places.
// A list that loses its elements in the walk can get one twice only by copyWithin.
func (found *structures) movedElsewhere(loop *shimast.Node, walked *loopWalk) *obstacle {
	list := walked.variable
	isMade := found.isMadeFor(found.analyzer.valueSymbol(list), loop)

	for _, moved := range found.storesIndex().reorders {
		repeats := walked.taken.isByPlace || moved.object == nil || isMethodCall(moved.place, copyWithinMethod)
		runs := isInside(moved.place, loop) || !isMade && found.runsAgain(moved.place, loop)

		if repeats && runs && found.canStand(moved.object, list) {
			return &obstacle{node: moved.place, reason: movesInWalkedList}
		}
	}

	return nil
}

// canStand reports whether an object of the index, which is nil when it can be every one, can be a list.
func (found *structures) canStand(object, list *shimast.Node) bool {
	return object == nil || found.analyzer.canMeet(skipOuter(object), list)
}

// movesElements reports whether a use of a list calls a method that can put an element at another
// place.
func movesElements(mention *shimast.Node) bool {
	access := withOuter(mention).Parent
	if !isMemberAccess(access) || skipOuter(access.Expression()) != mention {
		return false
	}

	return callOf(access) != nil && (access.Kind == shimast.KindElementAccessExpression ||
		slices.Contains(reorderingMethods(), access.Name().Text()))
}
