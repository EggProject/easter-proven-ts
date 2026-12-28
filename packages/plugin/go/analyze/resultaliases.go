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
	declared *shape
	// own is the declared type of the argument, or nil when the value shows it,
	// and node is its expression, or nil for a part of an argument.
	own      *shape
	node     *shimast.Node
	result   value
	argument value
	// asserted is set when the function gives the argument another type with a
	// type assertion: the declared types do not show which objects are shared.
	asserted bool
	// sameType is set when the TypeScript type of the result is the type of
	// the argument or of something in it: both references allow the same
	// writes.
	sameType bool
	// elements is set when the result is a new array whose elements are shared.
	elements bool
}

// aliasResults handles the arguments the result of a call can share objects
// with. Where the type of one reference allows a write that breaks a
// condition of the other, the facts of the other are unknown after the next
// write or call.
func (prover *prover) aliasResults(
	node, declaration *shimast.Node, effects *functionEffects, result, receiver value, arguments []value,
) {
	declared := anythingShape()
	if stepped := prover.analyzer.steppedType(node); stepped != nil {
		declared = arrayShape(stepped)
	} else if returned := prover.analyzer.returnedType(declaration); returned != nil {
		declared = prover.analyzer.shapeOf(returned)
	}

	callee := calleeOf(node)
	if disturbed := effects.disturbed.receiver; disturbed.returned && isMemberAccess(callee) {
		prover.aliasResult(&resultAlias{
			result: result, declared: declared, argument: receiver, own: nil, node: callee.Expression(),
			asserted: disturbed.asserted,
			sameType: prover.analyzer.typeOccursIn(node, callee.Expression()), elements: false,
		})
	}

	for index, argument := range arguments {
		disturbed := prover.analyzer.disturbedArgument(&effects.disturbed, node.Arguments(), index)
		if disturbed.returned {
			prover.aliasResult(&resultAlias{
				result: result, declared: declared, argument: argument, own: nil, node: node.Arguments()[index],
				asserted: disturbed.asserted,
				sameType: prover.analyzer.typeOccursIn(node, node.Arguments()[index]), elements: false,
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
	resultIdentity, argumentIdentity := identityOf(alias.result), identityOf(alias.argument)
	if resultIdentity != nil && resultIdentity == argumentIdentity {
		return
	}

	alias.link(resultIdentity, argumentIdentity)

	own := alias.own
	if own == nil {
		own = ownShapeOf(alias.argument)
	}

	if own == nil {
		prover.aliasLiteral(alias)

		return
	}

	if !alias.sameType || alias.asserted {
		prover.exposeAlias(alias, own)
	}

	prover.loosenAlias(alias)
}

// link records what the result shares with the argument.
func (alias *resultAlias) link(result, argument *identity) {
	if alias.elements {
		result.sharesElements(argument)
	} else {
		result.comesFrom(argument)
	}
}

// loosenAlias records that a write through one reference reaches what the
// other one has as readonly. A new array is no other reference to its source.
func (prover *prover) loosenAlias(alias *resultAlias) {
	switch {
	case !alias.elements:
		prover.loosenValue(alias.result)
		prover.loosenValue(alias.argument)
	case !alias.sameType || alias.asserted:
		prover.loosenValue(alias.argument)
	default:
	}
}

// exposeAlias exposes the argument when the type of the result allows a write
// that breaks a condition of it, and the result the other way round. A type
// assertion in the function can hide such a type from both.
func (prover *prover) exposeAlias(alias *resultAlias, own *shape) {
	if alias.asserted && prover.analyzer.hasConditions(own) || prover.analyzer.breaksInside(alias.declared, own) {
		prover.exposeValue(alias.argument)
	}

	if alias.asserted && prover.analyzer.hasConditions(alias.declared) ||
		prover.analyzer.breaksInside(own, alias.declared) {
		prover.exposeValue(alias.result)
	}
}

// aliasLiteral handles an argument without a declared type: the objects
// inside a literal have one.
func (prover *prover) aliasLiteral(alias *resultAlias) {
	if !alias.elements {
		prover.loosenAlias(alias)
		prover.heldIn(alias.declared, identityOf(alias.argument), identityOf(alias.result))
	}

	switch argument := alias.argument; {
	case argument.object != nil && argument.object.merged != nil:
		prover.aliasChoices(alias)
	case argument.object != nil:
		for _, literalField := range argument.object.literal {
			prover.aliasPart(alias, literalField.value)
		}
	case argument.array != nil:
		for index := range argument.array.snapshot.parts {
			prover.aliasPart(alias, argument.array.snapshot.parts[index].held())
		}
	default:
		prover.aliasUnknown(alias)
	}
}

// aliasChoices handles an argument that is one of several objects.
func (prover *prover) aliasChoices(alias *resultAlias) {
	for _, choice := range alias.argument.object.choices() {
		chosen := *alias
		chosen.argument = objectOf(choice)

		prover.aliasResult(&chosen)
	}
}

// aliasUnknown handles an argument the prover does not know: the declared type
// of its name shows what can be written through it, and without one the result
// is known for as long as this function changes no object the argument shares.
func (prover *prover) aliasUnknown(alias *resultAlias) {
	if alias.node == nil || alias.sameType || alias.argument.isScalar() || !prover.analyzer.isReference(alias.node) {
		return
	}

	breaks := false
	if own := prover.declaredTypeOf(alias.node); own != nil && own.kind != shapeAnything {
		breaks = prover.analyzer.breaksInside(own, alias.declared)
	} else if group := prover.valueGroups().groupOf(alias.node); group != nil {
		breaks = group.root().changed && prover.analyzer.hasConditions(alias.declared)
	}

	if breaks {
		prover.exposeValue(alias.result)
	}
}

func (prover *prover) aliasPart(alias *resultAlias, part value) {
	if part.object == nil && part.array == nil {
		return
	}

	prover.aliasResult(&resultAlias{
		result: alias.result, declared: alias.declared, argument: part, own: nil, node: nil,
		asserted: alias.asserted, sameType: false, elements: alias.elements,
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

	targets, sources := analyzer.objectsIn(held), analyzer.objectsIn(relied)

	return slices.ContainsFunc(targets, func(target *shape) bool {
		return slices.ContainsFunc(sources, func(source *shape) bool {
			return analyzer.canBreakAs(target, source)
		})
	})
}

// canBreakAs is canBreak for one object that has both types.
func (analyzer *Analyzer) canBreakAs(held, relied *shape) bool {
	switch held.kind {
	case shapeObject, shapeArray, shapeTuple:
		return analyzer.weakerName(held, relied)
	case shapeMap, shapeSet:
		// A write through one of them changes no object of another kind.
		return relied.kind != shapeObject && !relied.isList() && !analyzer.preservesShown(held, relied)
	default:
		return true
	}
}

// objectsIn are the types of the objects a value of a type can hold, itself
// first, and of every value whose type does not show what it holds. The caller
// does not change the list.
func (analyzer *Analyzer) objectsIn(declared *shape) []*shape {
	known, found := analyzer.typeObjects[declared]
	if !found {
		numbers := analyzer.objectPairs.valued.in(declared)
		known = make([]*shape, settings.EmptyLength, len(numbers))

		for _, number := range numbers {
			known = append(known, analyzer.objectPairs.valued.shapes[number])
		}

		analyzer.typeObjects[declared] = known
	}

	return known
}

// holdsNoObject reports whether a value of the type is never an object.
func holdsNoObject(declared *shape) bool {
	return declared.kind == shapeScalar || declared.kind == shapeLiteral || declared.kind == shapeTypeof
}

// partsOfShape are the types of the members, the elements, the fields and the
// indexed values of a type.
func partsOfShape(declared *shape) []*shape {
	parts := slices.Clone(declared.members)
	for _, inner := range declared.fields {
		parts = append(parts, inner.shape)
	}

	if declared.indexed != nil {
		parts = append(parts, declared.indexed)
	}

	return parts
}

// canBeSame reports whether an object can have both types: arrays with
// arrays and tuples, and object types when one has every required field of the
// other. An object type can name the elements of a list: { 0: number }.
func canBeSame(first, second *shape) bool {
	if first.isList() || second.isList() {
		return canBeOneList(first, second)
	}

	return first.kind == second.kind &&
		(first.kind != shapeObject || hasRequiredFields(first, second) || hasRequiredFields(second, first))
}

// canBeOneList is canBeSame for two types of which one is an array or a tuple.
func canBeOneList(first, second *shape) bool {
	if first.isList() && second.isList() {
		return canHoldTheSame(first, second)
	}

	return first.namesElements() || second.namesElements()
}

// canHoldTheSame reports whether two lists of these types can be one: the elements of
// a tuple can be those of the other one. An assertion gives a tuple another length.
func canHoldTheSame(first, second *shape) bool {
	if first.kind == shapeArray && second.kind == shapeArray {
		return true
	}

	places := max(len(first.members), len(second.members))
	if first.kind == second.kind {
		places = min(len(first.members), len(second.members))
	}

	for index := range places {
		if !canBeInOnePlace(first.elementAt(index), second.elementAt(index)) {
			return false
		}
	}

	return true
}

// namesElements reports whether an object type has a field or an index signature
// whose name is a number.
func (current *shape) namesElements() bool {
	return current.kind == shapeObject && (slices.ContainsFunc(current.fields, func(inner *field) bool {
		return isNumberName(inner.name)
	}) || slices.ContainsFunc(current.signatures, func(signature *signatureShape) bool {
		return signature.key.Kind == shimast.KindNumberKeyword
	}))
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

	pair := typePair{first: analyzer.checker.GetTypeAtLocation(container), second: wanted}

	occurs, found := analyzer.occurring[pair]
	if !found {
		occurs = analyzer.newTypeSearch().holds(pair.first,
			func(part *shimchecker.Type) bool { return part == wanted })
		analyzer.occurring[pair] = occurs
	}

	return occurs
}

// holds searches a type for a wanted one. A type can refer to itself, and
// can make a new type at every step: the search has an end (typeSearch), and
// then isEndless tells that a false is no answer. For typeOccursIn it keeps less.
func (search *typeSearch) holds(container *shimchecker.Type, wanted func(part *shimchecker.Type) bool) bool {
	analyzer := search.analyzer
	inside := func(part *shimchecker.Type) bool { return search.holds(part, wanted) }

	switch {
	case container == nil || search.seen[container] || search.isEndless():
		return false
	case wanted(container):
		return true
	case !analyzer.isReferenceType(container):
		return false
	case container.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(container.Types(), inside)
	case search.leaves(container):
		return false
	}

	search.enter(container)

	if analyzer.isArrayLike(container) {
		return slices.ContainsFunc(analyzer.typeArguments(container), inside)
	}

	if analyzer.declaredOutside(container.Symbol()) {
		return false
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, container),
		func(property *shimast.Symbol) bool {
			return inside(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}

// loosenValue records that another reference can write the fields and
// elements this value has as readonly: they are read again after a write.
func (prover *prover) loosenValue(current value) {
	switch {
	case current.object != nil && current.object.merged != nil:
		for _, choice := range current.object.choices() {
			prover.loosenValue(objectOf(choice))
		}
	case current.object != nil:
		prover.loosen(current.object.identity)
	case current.array != nil:
		prover.loosen(current.array.identity)
	default:
	}
}

// loosenTo records that a value is stored in a place of a declared type that
// allows writing what the value has as readonly.
func (prover *prover) loosenTo(declared *shape, stored value) {
	if stored.object != nil && stored.object.merged != nil {
		for _, choice := range stored.object.choices() {
			prover.loosenTo(declared, objectOf(choice))
		}

		return
	}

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
	if container == nil {
		return
	}

	if stored.object != nil && stored.object.merged != nil {
		for _, choice := range stored.object.choices() {
			prover.heldByWeaker(declared, objectOf(choice), container)
		}

		return
	}

	prover.heldIn(declared, identityOf(stored), container)
	prover.holdSource(stored, container)

	if own := ownShapeOf(stored); own != nil {
		prover.heldAs(declared, own, container)
	}
}

// heldAs is heldByWeaker for a value whose references have the type own.
func (prover *prover) heldAs(declared, own *shape, container *identity) {
	if !prover.analyzer.preserves(own, declared) {
		prover.expose(container)
	}

	if loosens(own, declared, map[shapePair]bool{}) {
		container.loose = true
	}
}

// holdSource records what gave the object that a container holds.
func (prover *prover) holdSource(stored value, container *identity) {
	if stored.source != nil && prover.analyzer.canBeObject(stored.source) {
		container.hold(stored.source)
	}
}

// heldIn records the container that an object was stored in. Code that can change
// the object already can change what the container holds, too: a reference of a
// weaker type, or a function that captured it.
func (prover *prover) heldIn(declared *shape, stored, container *identity) {
	if stored == nil || container == nil || !prover.analyzer.hasConditions(declared) {
		return
	}

	stored.holders = append(stored.holders, holdingPlace{declared: declared, container: container})

	switch {
	case stored.aliasedSince != notExposed:
		prover.expose(container)
	case stored.captured:
		prover.exposeUnanalysed(func() { prover.expose(container) })
	default:
	}
}

// isLoose reports whether another reference can write what the declared type
// of the object, or of a container it was read from, has as readonly.
func (current *identity) isLoose() bool {
	return current.reaches(func(reached *identity) bool { return reached.loose })
}

// loosen records that another reference can write what the declared type of
// the object, or of one of its origins, has as readonly.
func (prover *prover) loosen(object *identity) {
	prover.loosenings++
	object.loosenOnce(prover.loosenings)
}

// loosenOnce visits each origin once: two objects can have the same one, so the
// ways to it double with every step. The number of the walk is kept in the
// object, because a set of the visited ones costs memory for every call.
func (current *identity) loosenOnce(walk int) {
	if current.loosenedIn == walk {
		return
	}

	current.loosenedIn, current.loose = walk, true

	for _, origin := range current.origins {
		origin.loosenOnce(walk)
	}

	for _, origin := range current.elementOrigins {
		origin.loosenOnce(walk)
	}
}
