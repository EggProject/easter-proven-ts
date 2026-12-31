package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// The place that a value stands in, for the numbers that stand where an enum is asked for.

// expectedAt is the type that the place of an expression asks for, or nil when it asks for none.
func (check *enumCheck) expectedAt(node *shimast.Node) *shimchecker.Type {
	if !check.hasPlace(node) {
		return nil
	}

	return check.checker.GetContextualType(node, wholeContext)
}

// hasPlace reports whether the type that TypeScript expects of an expression is that of a
// place. It is none in two forms. In level ?? count without a place TypeScript expects the type
// of level of count, and the result can be both. What is copied into a literal is compared with
// the whole literal, because a later field can stand in its place: { ...row, level: Level.Low }.
func (check *enumCheck) hasPlace(node *shimast.Node) bool {
	child := node

	for parent := node.Parent; parent != nil; child, parent = parent, parent.Parent {
		if parent.Kind == shimast.KindSpreadAssignment || isFallback(parent) &&
			parent.AsBinaryExpression().Right == child &&
			check.checker.GetContextualType(parent, wholeContext) == nil {
			return false
		}

		if !handsPlaceOn(parent) {
			return true
		}
	}

	return true
}

// handsPlaceOn reports whether TypeScript expects of the parts of a form what the place of the
// form asks for.
func handsPlaceOn(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindParenthesizedExpression, shimast.KindConditionalExpression, shimast.KindNonNullExpression,
		shimast.KindArrayLiteralExpression, shimast.KindSpreadElement, shimast.KindObjectLiteralExpression,
		shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment:
		return true
	case shimast.KindBinaryExpression:
		return node.AsBinaryExpression().OperatorToken.Kind == shimast.KindCommaToken || isFallback(node)
	default:
		return false
	}
}

// isFallback reports whether an expression is the value on its left or the one on its right,
// and writes none of them.
func isFallback(node *shimast.Node) bool {
	if node.Kind != shimast.KindBinaryExpression {
		return false
	}

	operator := node.AsBinaryExpression().OperatorToken.Kind

	return givesEither(operator) && !isLogicalAssignment(operator)
}

// isStored reports whether an expression writes a value as it is, and is that value.
func isStored(node *shimast.Node) bool {
	if node.Kind != shimast.KindBinaryExpression {
		return false
	}

	operator := node.AsBinaryExpression().OperatorToken.Kind

	return operator == shimast.KindEqualsToken || isLogicalAssignment(operator)
}

// stored is value for an assignment: return (count = value) gives the number to the result,
// too. The place that is written is asked with the value on the right, and one report is enough.
func (check *enumCheck) stored(node *shimast.Node) {
	expected := check.expectedAt(node)
	if expected == nil {
		return
	}

	assignment := node.AsBinaryExpression()
	if check.combinesMembers(assignment.Right, expected) ||
		check.newEnumSearch().isNumberIn(check.typeOf(assignment.Right), check.typeOfPlace(assignment.Left)) {
		return
	}

	check.number(node, expected)
}
