package analyze

import shimast "github.com/microsoft/typescript-go/shim/ast"

// isDefaultValue reports whether an expression is the default of a part of a pattern or of a
// parameter: it runs, and its value counts, only where the part is undefined
// (https://tc39.es/ecma262/#sec-runtime-semantics-iteratordestructuringassignmentevaluation).
// In [first = 0] = list and ({ first: second = 0 } = value) the default is the right side of an
// assignment, and in ({ first = 0 } = value) it belongs to the short name.
func isDefaultValue(expression *shimast.Node) bool {
	switch parent := expression.Parent; parent.Kind {
	case shimast.KindBindingElement, shimast.KindParameter:
		return parent.Initializer() == expression
	case shimast.KindShorthandPropertyAssignment:
		return parent.AsShorthandPropertyAssignment().ObjectAssignmentInitializer == expression
	case shimast.KindBinaryExpression:
		return isPlainAssignment(parent) && parent.AsBinaryExpression().Right == expression &&
			isDefaultInPattern(parent)
	default:
		return false
	}
}

// assignedValue is the expression whose value a plain assignment gives to a target, a name or a
// member, with the assertions around it. It is nil when the value is not known: the target stands
// in a pattern, where = only gives a default, in the head of a loop, behind delete, or is written
// with another operator, or it is not written at all.
func assignedValue(target *shimast.Node) *shimast.Node {
	target = withOuter(target)

	assignment := target.Parent
	if assignment == nil || !isPlainAssignment(assignment) || assignment.AsBinaryExpression().Left != target ||
		isDefaultInPattern(assignment) {
		return nil
	}

	return assignment.AsBinaryExpression().Right
}
