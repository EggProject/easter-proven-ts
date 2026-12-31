package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// item as unknown as number gives an object a type that no object has. The ownership rules leave
// out what is a number for TypeScript, and the callbacks of an array count as run at once, so a
// name of such a type would hide the object from both. The way back, text as unknown as Item,
// says of a text that it is an object, so only a hidden object could make it true.

// obligateAssertedType records that an asserted value is of the asserted type, where the types
// show that it is not.
func (prover *prover) obligateAssertedType(assertion *shimast.Node, result value) {
	asserted := prover.analyzer.checker.GetTypeAtLocation(assertion)
	if isHeld(assertion) && prover.hidesObject(assertion, asserted, result) {
		prover.obligateFalseType(assertion, assertedType(assertion),
			" (an object that the assertion gives a type it does not have)")
	} else if prover.uncoversObject(assertion, result) {
		prover.obligateFalseType(assertion, assertedType(assertion),
			" (no object by its type, which the assertion gives the type of one)")
	}
}

// obligateDeclaredType does it for a variable that gets a value of the type any: TypeScript gives
// it every type without an assertion.
func (prover *prover) obligateDeclaredType(variable *shimast.VariableDeclaration, stored value) {
	checker := prover.analyzer.checker
	if variable.Type == nil || variable.Initializer == nil ||
		checker.GetTypeAtLocation(variable.Initializer).Flags()&shimchecker.TypeFlagsAny == noFlags {
		return
	}

	if prover.hidesObject(variable.Initializer, checker.GetTypeFromTypeNode(variable.Type), stored) {
		prover.obligateFalseType(variable.Initializer, variable.Type,
			" (an object that the variable gives a type it does not have)")
	}
}

func (prover *prover) obligateFalseType(given, asserted *shimast.Node, reason string) {
	text := nodeText(prover.file, given)

	prover.obligateUnknown(newShape(shapeUnsupported, nodeText(prover.file, asserted)), place{
		node:      given,
		target:    target("asserted value "+text, "", "asserts "+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}, text+reason)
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
func (prover *prover) hidesObject(given *shimast.Node, asserted *shimchecker.Type, result value) bool {
	checker := prover.analyzer.checker
	own := prover.sourceType(given)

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

// uncoversObject reports whether an assertion gives a value the type of an object although its own
// type shows a text, a number or another primitive value, also in a part of the two types. null,
// undefined and what is written as a literal hide no object.
func (prover *prover) uncoversObject(assertion *shimast.Node, result value) bool {
	own := prover.analyzer.checker.GetTypeAtLocation(skipOuter(assertion))
	asserted := prover.analyzer.checker.GetTypeAtLocation(assertion)

	if own.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags {
		return result.isScalar() && prover.analyzer.fitsOnlyObject(assertion)
	}

	if !prover.analyzer.isReferenceType(own) && isLiteralValue(assertion) {
		return false
	}

	search := uncoveredSearch{types: prover.analyzer.newTypeSearch(), seen: map[typePair]bool{}}

	return search.uncovers(own, asserted)
}

// fitsOnlyObject reports whether no primitive value has the members of the asserted type, as a text
// has those of { length: number } and of {}.
func (analyzer *Analyzer) fitsOnlyObject(assertion *shimast.Node) bool {
	asserted := analyzer.checker.GetTypeAtLocation(assertion)
	members := shimchecker.Checker_getPropertiesOfType(analyzer.checker, asserted)

	return isOnlyObject(asserted) && len(members) > settings.EmptyLength &&
		len(analyzer.primitivesWith(analyzer.shapeOf(assertedType(assertion)))) == settings.EmptyLength
}

// uncoveredSearch goes through the members that a type and the one asserted of it both have.
type uncoveredSearch struct {
	types *typeSearch
	seen  map[typePair]bool
}

func (search *uncoveredSearch) uncovers(own, asserted *shimchecker.Type) bool {
	checker := search.types.analyzer.checker
	if search.seen[typePair{first: own, second: asserted}] ||
		checker.IsTypeAssignableTo(own, asserted) || checker.IsTypeAssignableTo(asserted, own) {
		return false
	}

	search.seen[typePair{first: own, second: asserted}] = true
	search.types.enter(own)
	search.types.enter(asserted)

	switch {
	case search.types.isEndless():
		return true
	case !isOnlyObject(asserted):
		return false
	case !search.types.analyzer.isReferenceType(own):
		return !all(typeParts(own), func(part *shimchecker.Type) bool {
			return part.Flags()&(shimchecker.TypeFlagsNullable|shimchecker.TypeFlagsVoid) != noFlags
		})
	default:
		return search.uncoversMember(own, asserted) || search.uncoversElement(own, asserted)
	}
}

func (search *uncoveredSearch) uncoversMember(own, asserted *shimchecker.Type) bool {
	checker := search.types.analyzer.checker

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(checker, asserted),
		func(member *shimast.Symbol) bool {
			given := checker.GetPropertyOfType(own, member.Name())

			return given != nil && !isDeclaredByStandard(member) &&
				search.uncovers(checker.GetTypeOfSymbol(given), checker.GetTypeOfSymbol(member))
		})
}

func (search *uncoveredSearch) uncoversElement(own, asserted *shimchecker.Type) bool {
	analyzer := search.types.analyzer
	if !analyzer.isArrayLike(own) || !analyzer.isArrayLike(asserted) {
		return false
	}

	return slices.ContainsFunc(analyzer.typeArguments(own), func(given *shimchecker.Type) bool {
		return slices.ContainsFunc(analyzer.typeArguments(asserted), func(element *shimchecker.Type) bool {
			return search.uncovers(given, element)
		})
	})
}

// sourceType is the type of a value under its assertions. For a constant of the type any or
// unknown it is that of the expression that gives the constant its value.
func (prover *prover) sourceType(expression *shimast.Node) *shimchecker.Type {
	seen := map[*shimast.Node]bool{}

	for {
		expression = skipOuter(expression)

		own := prover.analyzer.checker.GetTypeAtLocation(expression)
		if own.Flags()&shimchecker.TypeFlagsAnyOrUnknown == noFlags || expression.Kind != shimast.KindIdentifier ||
			seen[expression] {
			return own
		}

		seen[expression] = true

		initial := constantInitializer(prover.symbolOf(expression))
		if initial == nil {
			return own
		}

		expression = initial
	}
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
