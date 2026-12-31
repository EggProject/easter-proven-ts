package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// item as unknown as number gives an object a type that no object has. The ownership rules leave
// out what is a number for TypeScript, and the callbacks of an array count as run at once, so a
// name of such a type would hide the object from both.

// obligateHeldAssertion records that an asserted value is of the asserted type, where something
// keeps the value under that type, or reads a member of it, and the types show that it is not.
func (prover *prover) obligateHeldAssertion(assertion *shimast.Node, result value) {
	if !isHeld(assertion) || !prover.hidesObject(assertion, result) {
		return
	}

	asserted := assertedType(assertion)
	text := nodeText(prover.file, assertion)

	prover.obligateUnknown(newShape(shapeUnsupported, nodeText(prover.file, asserted)), place{
		node:      assertion,
		target:    target("asserted value "+text, "", "asserts "+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}, text+" (an object that the assertion gives a type it does not have)")
}

// isHeld reports whether the value of an expression stays in use under the type of the
// expression: a name, a field or a result gets it, or a method of that type is called on it,
// which can keep a callback. What a call gets is checked there, and an operator reads it once.
func isHeld(expression *shimast.Node) bool {
	placed := outerParent(expression)

	switch placed.parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment,
		shimast.KindArrayLiteralExpression, shimast.KindReturnStatement, shimast.KindArrowFunction,
		shimast.KindBindingElement, shimast.KindParameter, shimast.KindYieldExpression, shimast.KindExportAssignment:
		return true
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return placed.parent.Expression() == placed.child
	case shimast.KindNonNullExpression, shimast.KindSatisfiesExpression:
		return isHeld(placed.parent)
	case shimast.KindConditionalExpression:
		return placed.parent.AsConditionalExpression().Condition != placed.child && isHeld(placed.parent)
	case shimast.KindBinaryExpression:
		binary := placed.parent.AsBinaryExpression()

		return binary.Right == placed.child &&
			(isAssignmentOperator(binary.OperatorToken.Kind) || isHeld(placed.parent))
	default:
		return false
	}
}

// hidesObject reports whether the asserted type hides the object that a value is: behind a
// primitive type or never, or behind a collection of the library that it is not. A value that a
// comparison has shown to be no object, such as undefined, is none.
func (prover *prover) hidesObject(assertion *shimast.Node, result value) bool {
	checker := prover.analyzer.checker
	asserted := checker.GetTypeAtLocation(assertion)
	own := checker.GetTypeAtLocation(skipOuter(assertion))

	if !mayBeObject(own) {
		return false
	}

	if !mayBeObject(asserted) || asserted.Flags()&shimchecker.TypeFlagsNever != noFlags {
		return result.object != nil || result.array != nil || isOnlyObject(own)
	}

	return isOnlyObject(own) && prover.analyzer.inferredCollection(asserted, unresolvedPart) != nil &&
		!checker.IsTypeAssignableTo(own, asserted) &&
		(isOfClass(own) || !checker.IsTypeAssignableTo(asserted, own))
}

// isOfClass reports whether a type is that of the objects of a class. An array has the type of a
// class with a forEach for TypeScript, which compares only the members, and is no object of it.
func isOfClass(current *shimchecker.Type) bool {
	return current.Symbol() != nil && current.Symbol().Flags()&shimast.SymbolFlagsClass != noFlags
}

func unresolvedPart(*shimchecker.Type) *shape { return unresolvedShape() }

// isOnlyObject reports whether every value of a type is an object.
func isOnlyObject(current *shimchecker.Type) bool {
	return len(typeParts(current)) > settings.EmptyLength && all(typeParts(current), func(part *shimchecker.Type) bool {
		return part.Flags()&shimchecker.TypeFlagsObject != noFlags
	})
}
