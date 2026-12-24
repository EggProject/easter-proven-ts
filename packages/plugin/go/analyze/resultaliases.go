package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// resultAlias is the result of a call that can be, hold or be a part of an
// argument: from then on two references reach the same object.
type resultAlias struct {
	result   value
	declared *shape
	argument value
	// asserted is set when the function gives the argument another type with a
	// type assertion: the declared types do not show which objects are shared.
	asserted bool
	// sameType is set when the TypeScript type of the result is the type of
	// the argument or of something in it: both references allow the same
	// writes.
	sameType bool
}

// aliasResults handles the arguments the result of a call can share objects
// with. Where the type of one reference allows a write that breaks a
// condition of the other, the facts of the other are unknown after the next
// write or call.
func (prover *prover) aliasResults(
	node, declaration *shimast.Node, effects *functionEffects, result, receiver value, arguments []value,
) {
	declared := anythingShape()
	if returned := prover.analyzer.returnedType(declaration); returned != nil {
		declared = prover.analyzer.shapeOf(returned)
	}

	callee := calleeOf(node)
	if disturbed := effects.disturbed.receiver; disturbed.returned && isMemberAccess(callee) {
		prover.aliasResult(&resultAlias{
			result: result, declared: declared, argument: receiver, asserted: disturbed.asserted,
			sameType: prover.analyzer.typeOccursIn(node, callee.Expression()),
		})
	}

	for index, argument := range arguments {
		if disturbed := effects.disturbed.at(index); disturbed.returned {
			prover.aliasResult(&resultAlias{
				result: result, declared: declared, argument: argument, asserted: disturbed.asserted,
				sameType: prover.analyzer.typeOccursIn(node, node.Arguments()[index]),
			})
		}
	}
}

// returnedType is the declared type of what a function returns, or resolves
// to for Promise<Type>.
func (analyzer *Analyzer) returnedType(declaration *shimast.Node) *shimast.Node {
	if promised := analyzer.promisedType(declaration.Type()); promised != nil {
		return promised
	}

	return declaration.Type()
}

func (prover *prover) aliasResult(alias *resultAlias) {
	if resultIdentity := identityOf(alias.result); resultIdentity != nil &&
		resultIdentity == identityOf(alias.argument) {
		return
	}

	own := ownShapeOf(alias.argument)
	if own == nil {
		prover.aliasLiteral(alias)

		return
	}

	if !alias.sameType || alias.asserted {
		prover.exposeAlias(alias, own)
	}

	prover.loosenValue(alias.result)
	prover.loosenValue(alias.argument)
}

// exposeAlias exposes the argument when the type of the result allows a write
// that breaks a condition of it, and the result the other way round. A type
// assertion in the function can hide such a type from both.
func (prover *prover) exposeAlias(alias *resultAlias, own *shape) {
	if alias.asserted && prover.analyzer.hasConditions(own) || prover.analyzer.canBreak(alias.declared, own) {
		prover.exposeValue(alias.argument)
	}

	if alias.asserted && prover.analyzer.hasConditions(alias.declared) ||
		prover.analyzer.canBreak(own, alias.declared) {
		prover.exposeValue(alias.result)
	}
}

// aliasLiteral handles an argument without a declared type: the objects
// inside a literal have one, any other value is not known, and the result is
// known only as long as nothing is written.
func (prover *prover) aliasLiteral(alias *resultAlias) {
	switch argument := alias.argument; {
	case argument.object != nil && argument.object.merged != nil:
		whenTrue, whenFalse := *alias, *alias
		whenTrue.argument = objectOf(argument.object.merged.whenTrue)
		whenFalse.argument = objectOf(argument.object.merged.whenFalse)

		prover.aliasResult(&whenTrue)
		prover.aliasResult(&whenFalse)
	case argument.object != nil:
		for _, literalField := range argument.object.literal {
			prover.aliasPart(alias, literalField.value)
		}
	case argument.array != nil:
		for index := range argument.array.snapshot.parts {
			prover.aliasPart(alias, argument.array.snapshot.parts[index].held())
		}
	default:
	}
}

func (prover *prover) aliasPart(alias *resultAlias, part value) {
	if part.object == nil && part.array == nil {
		return
	}

	prover.aliasResult(&resultAlias{
		result: alias.result, declared: alias.declared, argument: part, asserted: alias.asserted, sameType: false,
	})
}

// canBreak reports whether a reference of type held allows a write that
// breaks a condition of a value of type relied, when both reach the same
// objects in a way the types do not show: an object of one type can be an
// object anywhere inside the other.
func (analyzer *Analyzer) canBreak(held, relied *shape) bool {
	if !analyzer.hasConditions(relied) {
		return false
	}

	targets, sources := objectsIn(held), objectsIn(relied)

	return slices.ContainsFunc(targets, func(target *shape) bool {
		if target.kind != shapeObject && target.kind != shapeArray {
			return true
		}

		return slices.ContainsFunc(sources, func(source *shape) bool {
			return analyzer.weakerName(target, source)
		})
	})
}

// objectsIn are the types of the objects a value of a type can hold, itself
// first, and of every value whose type does not show what it holds.
func objectsIn(declared *shape) []*shape {
	return objectsInside(declared, map[*shape]bool{})
}

func objectsInside(declared *shape, seen map[*shape]bool) []*shape {
	if seen[declared] || holdsNoObject(declared) {
		return nil
	}

	seen[declared] = true

	var found []*shape
	if declared.kind != shapeUnion && declared.kind != shapeIntersection {
		found = append(found, declared)
	}

	for _, inner := range partsOfShape(declared) {
		found = append(found, objectsInside(inner, seen)...)
	}

	return found
}

// holdsNoObject reports whether a value of the type is never an object.
func holdsNoObject(declared *shape) bool {
	return declared.kind == shapeScalar || declared.kind == shapeLiteral || declared.kind == shapeTypeof
}

// partsOfShape are the types of the members, the elements and the fields of
// a type.
func partsOfShape(declared *shape) []*shape {
	parts := slices.Clone(declared.members)
	for _, inner := range declared.fields {
		parts = append(parts, inner.shape)
	}

	return parts
}

// canBeSame reports whether an object can have both types: arrays with
// arrays, and object types when one has every required field of the other.
func canBeSame(first, second *shape) bool {
	if first.kind != second.kind {
		return false
	}

	return first.kind != shapeObject || hasRequiredFields(first, second) || hasRequiredFields(second, first)
}

func hasRequiredFields(current, required *shape) bool {
	return !slices.ContainsFunc(required.fields, func(needed *field) bool {
		_, found := current.field(needed.name)

		return !found && !needed.optional
	})
}

// typeOccursIn reports whether the TypeScript type of the expression result
// is the type of the expression container, or of an element or a field in it.
func (analyzer *Analyzer) typeOccursIn(result, container *shimast.Node) bool {
	wanted := analyzer.checker.GetTypeAtLocation(result)
	if wanted == nil {
		return false
	}

	wanted = analyzer.checker.GetNonNullableType(wanted)

	return analyzer.typeHolds(analyzer.checker.GetTypeAtLocation(container), wanted, map[*shimchecker.Type]bool{})
}

// typeHolds searches a type that can refer to itself, and that can make a new
// type at every step. The search ends after a number of types, and then the
// type counts as one that does not occur, which keeps less.
func (analyzer *Analyzer) typeHolds(container, wanted *shimchecker.Type, seen map[*shimchecker.Type]bool) bool {
	switch {
	case container == nil || seen[container] || len(seen) >= settings.MaximumSearchedTypes:
		return false
	case container == wanted:
		return true
	case container.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(container.Types(), func(member *shimchecker.Type) bool {
			return analyzer.typeHolds(member, wanted, seen)
		})
	case container.Flags()&referenceFlags == noFlags:
		return false
	}

	seen[container] = true

	if analyzer.isArrayLike(container) {
		return slices.ContainsFunc(analyzer.typeArguments(container), func(element *shimchecker.Type) bool {
			return analyzer.typeHolds(element, wanted, seen)
		})
	}

	if analyzer.declaredOutside(container.Symbol()) {
		return false
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, container),
		func(property *shimast.Symbol) bool {
			return analyzer.typeHolds(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property), wanted, seen)
		})
}

// loosenValue records that another reference can write the fields and
// elements this value has as readonly: they are read again after a write.
func (prover *prover) loosenValue(current value) {
	switch {
	case current.object != nil && current.object.merged != nil:
		prover.loosenValue(objectOf(current.object.merged.whenTrue))
		prover.loosenValue(objectOf(current.object.merged.whenFalse))
	case current.object != nil:
		current.object.identity.loose = true
	case current.array != nil:
		current.array.identity.loose = true
	default:
	}
}

// loosenTo records that a value is stored in a place of a declared type that
// allows writing what the value has as readonly.
func (prover *prover) loosenTo(declared *shape, stored value) {
	if own := ownShapeOf(stored); own != nil && loosens(declared, own, map[shapePair]bool{}) {
		prover.loosenValue(stored)
	}
}

// loosens reports whether a reference of type target allows writing a field
// or an element that is readonly in source. A target that does not show a
// readonly field does, because an assertion can write it.
func loosens(target, source *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: target, source: source}
	if target == source || seen[pair] {
		return false
	}

	seen[pair] = true
	targetInner, _ := optionalInner(target)
	sourceInner, _ := optionalInner(source)

	switch {
	case targetInner.kind != sourceInner.kind:
		return fixesFields(sourceInner, map[*shape]bool{})
	case sourceInner.kind == shapeObject:
		return slices.ContainsFunc(sourceInner.fields, func(sourceField *field) bool {
			return loosensField(targetInner, sourceField, seen)
		})
	case sourceInner.kind == shapeArray:
		return sourceInner.readonly && !targetInner.readonly ||
			loosens(targetInner.element(), sourceInner.element(), seen)
	default:
		return false
	}
}

func loosensField(target *shape, sourceField *field, seen map[shapePair]bool) bool {
	targetField, found := target.field(sourceField.name)
	if !found {
		return sourceField.readonly || fixesFields(sourceField.shape, map[*shape]bool{})
	}

	return sourceField.readonly && !targetField.readonly || loosens(targetField.shape, sourceField.shape, seen)
}

// heldByWeaker handles a value stored in a field or an element of container
// while a reference the function already has can still write it: when the
// type of that reference does not keep the conditions of the place, the facts
// of the container are unknown after the next write or call.
func (prover *prover) heldByWeaker(declared *shape, stored value, container *identity) {
	if stored.object != nil && stored.object.merged != nil {
		prover.heldByWeaker(declared, objectOf(stored.object.merged.whenTrue), container)
		prover.heldByWeaker(declared, objectOf(stored.object.merged.whenFalse), container)

		return
	}

	own := ownShapeOf(stored)
	if own == nil || container == nil {
		return
	}

	if !prover.analyzer.preserves(own, declared) {
		prover.expose(container)
	}

	if loosens(own, declared, map[shapePair]bool{}) {
		container.loose = true
	}
}

// isLoose reports whether another reference can write what the declared type
// of the object, or of a container it was read from, has as readonly.
func (current *identity) isLoose() bool {
	for current != nil {
		if current.loose {
			return true
		}

		switch {
		case current.parentObject != nil:
			current = current.parentObject.identity
		case current.parentArray != nil:
			current = current.parentArray.identity
		default:
			return false
		}
	}

	return false
}
