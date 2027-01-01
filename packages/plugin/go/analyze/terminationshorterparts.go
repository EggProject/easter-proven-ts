package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file knows the forms in which a loop puts a shorter part of a list in the place of the
// list, or cuts the list to a length below the one that its condition shows. The length in the
// middle of a round is never above the one at its start, because every write of the list in the
// loop has one of these forms.

// isPart reports whether an expression gives a new list with fewer elements than the list, when
// that has one: an empty list, the list without its first or its last elements, or a constant
// that holds such a part
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.slice).
func (taken *takenList) isPart(source *shimast.Node) bool {
	switch source.Kind {
	case shimast.KindIdentifier:
		return taken.isRest(taken.prover.analyzer.variableOf(source))
	case shimast.KindArrayLiteralExpression:
		return len(source.Elements()) == settings.EmptyLength
	default:
		return taken.isMethodOfList(source, sliceMethod) && leavesOneOut(source.Arguments())
	}
}

// isPartInDeclaration is isPart for the value of a constant.
func (taken *takenList) isPartInDeclaration(value *shimast.Node) bool {
	return outerAssertion(value) == nil && skipOuter(value).Kind != shimast.KindIdentifier &&
		taken.isPart(skipOuter(value))
}

// leavesOneOut reports whether slice with these arguments leaves out at least one element of
// every list that has one: it starts behind the first one, or ends in front of the last one.
func leavesOneOut(arguments []*shimast.Node) bool {
	if len(arguments) == settings.EmptyLength || slices.ContainsFunc(arguments, isSpread) {
		return false
	}

	return isPositiveInteger(arguments[settings.FirstArgument]) ||
		len(arguments) > settings.SecondArgument && isBehindEnd(arguments[settings.SecondArgument])
}

// isBehindEnd reports whether an expression is a written number such as -1, which slice and
// splice count from the end of a list.
func isBehindEnd(expression *shimast.Node) bool {
	number, isNumber := signedNumber(expression)

	return isNumber && number <= -singleMember
}

// isPosition reports whether an expression is the start of a splice at which every list with an
// element has one: 0, a number such as -1, or the length without a positive number. A number
// that is too far from the end is the start of the list
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.splice).
func (taken *takenList) isPosition(expression *shimast.Node) bool {
	if isWrittenZero(expression) || isBehindEnd(expression) {
		return true
	}

	expression = skipOuter(expression)
	if expression.Kind != shimast.KindBinaryExpression {
		return false
	}

	difference := expression.AsBinaryExpression()

	return difference.OperatorToken.Kind == shimast.KindMinusToken && taken.isLength(difference.Left) &&
		isPositiveInteger(difference.Right)
}

// shortensPath reports whether the expression is a path such as this.#waiting whose list the
// loop replaces only by a shorter part of it, at the same path. Nothing else that the loop runs
// may write a place that can be the one of the path.
func (taken *takenList) shortensPath() bool {
	others := *taken.found
	others.written = slices.DeleteFunc(slices.Clone(others.written), func(place writtenPlace) bool {
		return place.access != nil && isInside(place.access, taken.found.loop) &&
			outerFunction(place.access) == outerFunction(taken.found.loop) &&
			taken.isList(place.access) && taken.isShortenedAt(place.access)
	})

	return others.keepsPath(taken.list)
}

// cutsToLimit reports whether an assignment gives a length a number that the condition of the
// loop shows to be below the length at the start of the round, as in
// while (values.length > most) values.length = most.
func (found *growth) cutsToLimit(node *shimast.Node) bool {
	condition := goesOnWhile(found.loop)
	if condition == nil || !isPlainAssignment(node) || isDefaultInPattern(node) {
		return false
	}

	assignment := node.AsBinaryExpression()

	return slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool {
		sides := lessThan(part)

		return sides.larger != nil && isLengthRead(sides.larger) &&
			found.analyzer.isSamePath(sides.larger, assignment.Left) &&
			found.isBelow(assignment.Right, sides)
	})
}

// isBelow reports whether a value is below the larger side of a comparison, because it is not
// above the smaller one.
func (found *growth) isBelow(value *shimast.Node, sides orderedSides) bool {
	limit, isNumber := literalNumber(sides.smaller)
	if number, isWritten := literalNumber(value); isNumber && isWritten {
		return number < limit || number == limit && !sides.canBeEqual
	}

	constant := found.analyzer.namedVariable(sides.smaller)

	return constant != nil && !sides.canBeEqual && found.analyzer.namedVariable(value) == constant &&
		found.isPlainOperand(sides.smaller) && !found.analyzer.isGivenAgain(constant)
}
