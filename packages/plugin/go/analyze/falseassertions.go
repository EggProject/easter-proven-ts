package analyze

import (
	"cmp"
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
	} else if prover.uncoversObject(assertion, assertedType(assertion), result) {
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
	} else if prover.uncoversObject(variable.Initializer, variable.Type, stored) {
		prover.obligateFalseType(variable.Initializer, variable.Type,
			" (no object by its type, which the variable gives the type of one)")
	}
}

func (prover *prover) obligateFalseType(given, asserted *shimast.Node, reason string) {
	text := nodeText(prover.file, given)

	prover.obligateUnknown(newShape(shapeUnsupported, nodeText(prover.file, asserted)),
		assertedPlace(prover.file, given), text+reason)
}

// assertedPlace is where a value gets a type without a proof.
func assertedPlace(file *shimast.SourceFile, given *shimast.Node) place {
	text := nodeText(file, given)

	return place{
		node:      given,
		target:    target("asserted value "+text, "", "asserts "+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}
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
	case shimast.KindNonNullExpression, shimast.KindSatisfiesExpression, shimast.KindAwaitExpression:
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

// hidesObject reports whether the asserted type hides the object that a value is: behind a type
// that no object has, such as a number, a branded text or never, or behind a collection of the
// library that it is not. A value that a comparison has shown to be no object, such as undefined,
// is none.
func (prover *prover) hidesObject(given *shimast.Node, asserted *shimchecker.Type, result value) bool {
	checker := prover.analyzer.checker

	own := prover.sourceType(given).own
	if !mayBeObject(own) {
		return false
	}

	own, asserted = checker.GetNonNullableType(own), checker.GetNonNullableType(asserted)
	if !prover.analyzer.isReferenceType(asserted) {
		return result.object != nil || result.array != nil || prover.analyzer.isOnlyObject(own)
	}

	return prover.analyzer.isOnlyObject(own) && prover.analyzer.showsCollection(asserted, own) &&
		!checker.IsTypeAssignableTo(own, asserted) &&
		(isOfClass(own) || !checker.IsTypeAssignableTo(asserted, own))
}

// showsCollection reports whether a type has a list, a Map or a Set of the library in it, or a
// tuple where the value itself is no list.
func (analyzer *Analyzer) showsCollection(asserted, own *shimchecker.Type) bool {
	return slices.ContainsFunc(typeParts(asserted), func(part *shimchecker.Type) bool {
		return shimchecker.IsTupleType(part) && !analyzer.isArrayLike(own) ||
			analyzer.inferredCollection(part, unresolvedPart) != nil
	})
}

// uncoversObject reports whether a value gets the type of an object although its own type shows a
// text, a number or another primitive value, also in a part of the two types. null, undefined, what
// is written as a literal and the result of a prefix operator such as -1 hide no object.
func (prover *prover) uncoversObject(given, written *shimast.Node, result value) bool {
	source := prover.sourceType(given)
	own := source.own
	asserted := prover.analyzer.checker.GetTypeFromTypeNode(written)
	search := uncoveredSearch{types: prover.analyzer.newTypeSearch(), seen: map[typePair]bool{}}

	switch {
	case !prover.analyzer.isReferenceType(own):
		isWritten := isLiteralValue(given) || skipOuter(given).Kind == shimast.KindPrefixUnaryExpression

		return !isWritten && search.uncovers(own, asserted)
	case own.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags || source.passed&shimchecker.TypeFlagsAny != noFlags:
		// Every write through any is right for TypeScript, so a member can have another type since.
		return result.isScalar() && search.fitsOnlyObject(asserted)
	default:
		return search.uncovers(own, asserted)
	}
}

// uncoveredSearch goes through the members that a type and the one asserted of it both have.
type uncoveredSearch struct {
	types *typeSearch
	seen  map[typePair]bool
}

func (search *uncoveredSearch) uncovers(own, asserted *shimchecker.Type) bool {
	own, asserted = search.present(own), search.present(search.constraintOf(asserted))
	if search.seen[typePair{first: own, second: asserted}] || search.areRelated(own, asserted) {
		return false
	}

	search.seen[typePair{first: own, second: asserted}] = true
	search.types.enter(own)
	search.types.enter(asserted)

	switch {
	case search.types.isEndless():
		return true
	case !search.types.analyzer.isReferenceType(own):
		return own.Flags()&shimchecker.TypeFlagsVoid == noFlags && search.leavesOnlyObject(own, asserted)
	case !all(typeParts(asserted), isAlwaysObject):
		return false
	default:
		return search.uncoversPart(own, asserted)
	}
}

func (search *uncoveredSearch) uncoversPart(own, asserted *shimchecker.Type) bool {
	return search.uncoversMember(own, asserted) || search.uncoversElement(own, asserted) ||
		search.uncoversKey(own, asserted) || search.uncoversResult(own, asserted)
}

// fitsOnlyObject reports whether no primitive value has the members of an asserted type, as a text
// has those of { length: number } and of {}.
func (search *uncoveredSearch) fitsOnlyObject(asserted *shimchecker.Type) bool {
	parts := typeParts(search.present(search.constraintOf(asserted)))

	return len(parts) > settings.EmptyLength && all(parts, func(part *shimchecker.Type) bool {
		return isAlwaysObject(part) && search.types.analyzer.hasMembersOfNoPrimitive(part)
	})
}

// hasMembersOfNoPrimitive reports whether TypeScript accepts no primitive value for a type of
// objects. A type without members says too little, but for object.
func (analyzer *Analyzer) hasMembersOfNoPrimitive(current *shimchecker.Type) bool {
	members := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	return current.Flags()&shimchecker.TypeFlagsNonPrimitive != noFlags ||
		len(members) > settings.EmptyLength &&
			len(analyzer.primitivesHaving(analyzer.membersOfType(current))) == settings.EmptyLength
}

// present is a type without undefined and null, which are no objects.
func (search *uncoveredSearch) present(current *shimchecker.Type) *shimchecker.Type {
	return search.types.analyzer.checker.GetNonNullableType(current)
}

// constraintOf is the type that every value of a type parameter has, or the type itself.
func (search *uncoveredSearch) constraintOf(current *shimchecker.Type) *shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsTypeParameter == noFlags {
		return current
	}

	return cmp.Or(search.types.analyzer.checker.GetBaseConstraintOfType(current), current)
}

// areRelated reports whether TypeScript gives a value of one of the two types to a place for the
// other one.
func (search *uncoveredSearch) areRelated(own, asserted *shimchecker.Type) bool {
	checker := search.types.analyzer.checker

	return checker.IsTypeAssignableTo(own, asserted) || checker.IsTypeAssignableTo(asserted, own)
}

// leavesOnlyObject reports whether an asserted type has a part that is an object, and no part that
// a value of a primitive type can be, as a text can be a "none" | Item.
func (search *uncoveredSearch) leavesOnlyObject(own, asserted *shimchecker.Type) bool {
	parts := typeParts(asserted)

	return slices.ContainsFunc(parts, isAlwaysObject) &&
		!slices.ContainsFunc(parts, func(part *shimchecker.Type) bool {
			return !isAlwaysObject(part) &&
				(search.types.analyzer.isReferenceType(part) || search.areRelated(own, part))
		})
}

func (search *uncoveredSearch) uncoversMember(own, asserted *shimchecker.Type) bool {
	checker := search.types.analyzer.checker

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(checker, asserted),
		func(member *shimast.Symbol) bool {
			if isDeclaredByStandard(member) {
				return false
			}

			asked := checker.GetTypeOfSymbol(member)
			if given := checker.GetPropertyOfType(own, member.Name()); given != nil {
				return search.uncovers(checker.GetTypeOfSymbol(given), asked)
			}

			return !isLibraryType(own) && search.uncoversUnder(own, checker.GetStringType(), asked)
		})
}

// uncoversElement compares what two types of the library hold, such as the values of a Set. Where
// the positions of the type arguments say nothing, as for a Map under the type of an Iterable, any
// of the elements of one stands for any of the other.
func (search *uncoveredSearch) uncoversElement(own, asserted *shimchecker.Type) bool {
	analyzer := search.types.analyzer

	if positions, known := analyzer.comparedPositions(own, asserted); known {
		return search.uncoversPosition(
			analyzer.typeArguments(own)[:positions], analyzer.typeArguments(asserted)[:positions])
	}

	asked := analyzer.elementsOf(asserted)

	return slices.ContainsFunc(analyzer.elementsOf(own), func(one *shimchecker.Type) bool {
		return slices.ContainsFunc(asked, func(element *shimchecker.Type) bool {
			return search.uncovers(one, element)
		})
	})
}

// elementsOf are the types of what an array or a tuple holds, and of what another object gives
// when it is iterated.
func (analyzer *Analyzer) elementsOf(current *shimchecker.Type) []*shimchecker.Type {
	if analyzer.isArrayLike(current) {
		return analyzer.typeArguments(current)
	}

	return analyzer.iterated(current)
}

func (search *uncoveredSearch) uncoversPosition(given, asked []*shimchecker.Type) bool {
	for position, one := range given {
		if search.uncovers(one, asked[position]) {
			return true
		}
	}

	return false
}

// comparedPositions is the number of the type arguments that stand for the same part of two types,
// or false when their positions say nothing. Two types of the library with equally many list the
// same parts, such as Map and ReadonlyMap; Map and Iterable do not.
func (analyzer *Analyzer) comparedPositions(own, asserted *shimchecker.Type) (int, bool) {
	if shimchecker.IsTupleType(own) && shimchecker.IsTupleType(asserted) {
		return min(placedElements(own), placedElements(asserted)), true
	}

	positions := len(analyzer.typeArguments(own))

	return positions, positions == len(analyzer.typeArguments(asserted)) &&
		isLibraryType(own) && isLibraryType(asserted)
}

// placedElements is the number of the elements of a tuple whose position is known: after a rest
// element that is not the last one, it is not.
func placedElements(tuple *shimchecker.Type) int {
	const placed = shimchecker.ElementFlagsRequired | shimchecker.ElementFlagsOptional

	flags := tuple.Target().AsTupleType().ElementFlags()
	for position, flag := range flags {
		if flag&placed == noFlags && position < len(flags)-incrementStep {
			return position
		}
	}

	return len(flags)
}

// uncoversKey compares the values under the keys of two types, such as Record<string, string>.
func (search *uncoveredSearch) uncoversKey(own, asserted *shimchecker.Type) bool {
	if isLibraryType(own) || isLibraryType(asserted) {
		return false
	}

	for _, asked := range shimchecker.Checker_getIndexInfosOfType(search.types.analyzer.checker, asserted) {
		if search.uncoversShared(own, asked.KeyType(), asked.ValueType()) ||
			search.uncoversNamed(own, asked.ValueType()) {
			return true
		}
	}

	return false
}

// uncoversShared compares the values under the keys that two types share.
func (search *uncoveredSearch) uncoversShared(own, key, asserted *shimchecker.Type) bool {
	for _, given := range shimchecker.Checker_getIndexInfosOfType(search.types.analyzer.checker, own) {
		if search.types.analyzer.shareKeys(given.KeyType(), key) && search.uncovers(given.ValueType(), asserted) {
			return true
		}
	}

	return false
}

// shareKeys reports whether a member can stand under both of two types of keys: a number is a text
// as a key, and so is every key of a template such as `a${string}`.
func (analyzer *Analyzer) shareKeys(first, second *shimchecker.Type) bool {
	const texts = shimchecker.TypeFlagsString | shimchecker.TypeFlagsNumber | shimchecker.TypeFlagsTemplateLiteral

	everyText := analyzer.checker.GetStringType()

	return first == second || (first == everyText || second == everyText) &&
		first.Flags()&texts != noFlags && second.Flags()&texts != noFlags
}

// uncoversResult compares what two functions give back. Which form of an overloaded or a generic
// function a call takes is not known here.
func (search *uncoveredSearch) uncoversResult(own, asserted *shimchecker.Type) bool {
	analyzer := search.types.analyzer

	given, asked := analyzer.callSignatures(own), analyzer.callSignatures(asserted)
	if len(given) != singleMember || len(asked) != singleMember ||
		len(given[settings.FirstElement].TypeParameters()) > settings.EmptyLength ||
		len(asked[settings.FirstElement].TypeParameters()) > settings.EmptyLength {
		return false
	}

	return search.uncovers(
		shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, given[settings.FirstElement]),
		shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, asked[settings.FirstElement]))
}

// uncoversNamed compares the members of a type with the values under the keys of another one, where
// no member can be an object: { title: string } has none for a Record<string, Item>.
func (search *uncoveredSearch) uncoversNamed(own, asserted *shimchecker.Type) bool {
	checker := search.types.analyzer.checker
	members := shimchecker.Checker_getPropertiesOfType(checker, own)

	return !slices.ContainsFunc(members, func(member *shimast.Symbol) bool {
		return search.types.analyzer.isReferenceType(checker.GetTypeOfSymbol(member))
	}) && slices.ContainsFunc(members, func(member *shimast.Symbol) bool {
		return search.uncovers(checker.GetTypeOfSymbol(member), asserted)
	})
}

func (search *uncoveredSearch) uncoversUnder(own, key, asserted *shimchecker.Type) bool {
	for _, given := range shimchecker.Checker_getIndexInfosOfType(search.types.analyzer.checker, own) {
		if given.KeyType() == key && search.uncovers(given.ValueType(), asserted) {
			return true
		}
	}

	return false
}

// isAlwaysObject reports whether every value of a part of a type is an object. An intersection
// with a primitive type, such as string & { brand: "Name" }, is a value of that one.
func isAlwaysObject(part *shimchecker.Type) bool {
	if part.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
		return all(part.Types(), isAlwaysObject)
	}

	return part.Flags()&(shimchecker.TypeFlagsObject|shimchecker.TypeFlagsNonPrimitive) != noFlags
}

// assertedSource is what the types say of a value under its assertions and its constants.
type assertedSource struct {
	own *shimchecker.Type
	// passed are the flags of any and unknown that the constants on the way have.
	passed shimchecker.TypeFlags
}

// sourceType is the type of a value under its assertions. For a constant of the type any or
// unknown it is that of the expression that gives the constant its value.
func (prover *prover) sourceType(expression *shimast.Node) assertedSource {
	checker := prover.analyzer.checker
	current, seen := skipOuter(expression), map[*shimast.Node]bool{}
	source := assertedSource{own: checker.GetTypeAtLocation(current), passed: noFlags}

	for initial := prover.analyzer.hiddenInitializer(current); initial != nil && !seen[initial]; {
		seen[initial] = true
		source.passed |= checker.GetTypeOfSymbol(prover.analyzer.valueSymbol(current)).Flags()
		current = skipOuter(initial)
		source.own = checker.GetTypeAtLocation(current)
		initial = prover.analyzer.hiddenInitializer(current)
	}

	return source
}

// hiddenInitializer is the value of a constant whose type any or unknown hides what it is, or nil
// for every other expression.
func (analyzer *Analyzer) hiddenInitializer(expression *shimast.Node) *shimast.Node {
	if expression.Kind != shimast.KindIdentifier ||
		!analyzer.showsAnyObject(analyzer.checker.GetTypeAtLocation(expression)) {
		return nil
	}

	symbol := analyzer.valueSymbol(expression)
	if symbol == nil || analyzer.checker.GetTypeOfSymbol(symbol).Flags()&shimchecker.TypeFlagsAnyOrUnknown == noFlags {
		return nil
	}

	return constantInitializer(symbol)
}

// showsAnyObject reports whether a type says nothing about an object but that it can be one: any,
// unknown, and what a comparison leaves of unknown, which is {} or object.
func (analyzer *Analyzer) showsAnyObject(current *shimchecker.Type) bool {
	return slices.ContainsFunc(typeParts(current), func(part *shimchecker.Type) bool {
		return part.Flags()&(shimchecker.TypeFlagsAnyOrUnknown|shimchecker.TypeFlagsNonPrimitive) != noFlags ||
			analyzer.isEmptyObject(part)
	})
}

// isOfClass reports whether a type is that of the objects of a class. An array has the type of a
// class with a forEach for TypeScript, which compares only the members, and is no object of it.
func isOfClass(current *shimchecker.Type) bool {
	return current.Symbol() != nil && current.Symbol().Flags()&shimast.SymbolFlagsClass != noFlags
}

func unresolvedPart(*shimchecker.Type) *shape { return unresolvedShape() }

// isOnlyObject reports whether every value of a type is an object. A text is a value of {} too,
// which a comparison leaves of unknown, and no object of a class without members.
func (analyzer *Analyzer) isOnlyObject(current *shimchecker.Type) bool {
	return len(typeParts(current)) > settings.EmptyLength && all(typeParts(current), func(part *shimchecker.Type) bool {
		return isAlwaysObject(part) && (isOfClass(part) || !analyzer.isEmptyObject(part))
	})
}
