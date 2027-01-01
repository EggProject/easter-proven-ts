package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// A set can take a type with a condition that its get does not have (TypeScript 5.1), so the
// type of the field, which is that of the get, does not show what a write asks for. An object
// with such a set that gets a weaker type, { price: number }, can be written through it with a
// value that the set refuses.

// askingSetters are the fields among the members of a class or an object type whose set asks for
// more than the field shows.
func (analyzer *Analyzer) askingSetters(resolved *shape, members []*shimast.Node) []*field {
	setters := analyzer.settersAmong(resolved, members, func(member *shimast.Node) bool {
		return member.Kind == shimast.KindSetAccessor && !isStatic(member)
	})
	analyzer.asksInSetters = analyzer.asksInSetters || len(setters) > settings.EmptyLength

	return setters
}

// settersAmong is askingSetters for the members that isSetter accepts.
func (analyzer *Analyzer) settersAmong(
	resolved *shape, members []*shimast.Node, isSetter func(member *shimast.Node) bool,
) []*field {
	var setters []*field

	for _, member := range members {
		if !isSetter(member) {
			continue
		}

		if setter := analyzer.askingSetter(resolved, member); setter != nil {
			setters = append(setters, setter)
		}
	}

	return setters
}

// askingSetter is the field of a set that asks for more than the field shows, or nil.
func (analyzer *Analyzer) askingSetter(resolved *shape, member *shimast.Node) *field {
	name, named := analyzer.fieldName(member)
	if !named {
		return nil
	}

	taken := analyzer.shapeOf(writtenAnnotation(member))
	if shown, found := resolved.field(name); !analyzer.hasConditions(taken) ||
		found && analyzer.fulfils(shown.shape, taken, map[shapePair]bool{}) {
		return nil
	}

	return plainField(name, taken)
}

// isUntypedSetter reports whether a member is a set that no declared type shows: one of an
// object literal, or a static one of a class.
func isUntypedSetter(member *shimast.Node) bool {
	return member != nil && member.Kind == shimast.KindSetAccessor &&
		(member.Parent.Kind == shimast.KindObjectLiteralExpression || isStatic(member))
}

// hasUntypedSetters reports whether the project has such a set with a condition.
func (analyzer *Analyzer) hasUntypedSetters() bool {
	if analyzer.untypedSetters == nil {
		found := slices.ContainsFunc(analyzer.memberIndex().kinds[setterMember], func(setter memberFunction) bool {
			return isUntypedSetter(setter.declaration) &&
				analyzer.hasConditions(analyzer.shapeOf(writtenAnnotation(setter.declaration)))
		})
		analyzer.untypedSetters = &found
	}

	return *analyzer.untypedSetters
}

// untypedSearch makes types of what the sets of literals and of the static side of classes ask for.
type untypedSearch struct {
	analyzer *Analyzer
	// known are the answers so far, nil for a type that is being looked at.
	known map[*shimchecker.Type]*shape
}

// shapeOf is what such sets ask for in a type and in its parts, or nil when it has none.
func (search *untypedSearch) shapeOf(made *shimchecker.Type) *shape {
	if known, found := search.known[made]; found {
		return known
	}

	search.known[made] = nil

	if search.analyzer.isArrayLike(made) {
		search.known[made] = search.listOf(search.analyzer.typeArguments(made))
	} else if made.Symbol() != nil {
		search.known[made] = search.objectOf(made)
	}

	return search.known[made]
}

// objectOf is shapeOf for an object.
func (search *untypedSearch) objectOf(made *shimchecker.Type) *shape {
	resolved := newShape(shapeObject, made.Symbol().Name())

	for _, property := range search.analyzer.checker.GetPropertiesOfType(made) {
		resolved.setters = append(resolved.setters,
			search.analyzer.settersAmong(resolved, property.Declarations(), isUntypedSetter)...)

		if held := search.partOf(search.analyzer.checker.GetTypeOfSymbol(property)); held != nil {
			resolved.fields = append(resolved.fields, plainField(property.Name(), held))
		}
	}

	if len(resolved.setters)+len(resolved.fields) == settings.EmptyLength {
		return nil
	}

	return resolved
}

// listOf is shapeOf for an array or a tuple.
func (search *untypedSearch) listOf(members []*shimchecker.Type) *shape {
	isFound, held := false, make([]*shape, len(members))

	for index, member := range members {
		held[index] = search.partOf(member)
		if held[index] == nil {
			held[index] = anythingShape()
		} else {
			isFound = true
		}
	}

	if !isFound {
		return nil
	}

	return newShape(shapeTuple, "", held...)
}

// partOf is shapeOf for a type that can be a union: what each of its members asks for.
func (search *untypedSearch) partOf(made *shimchecker.Type) *shape {
	var found []*shape

	for _, part := range typeParts(made) {
		if asked := search.shapeOf(part); asked != nil {
			found = append(found, asked)
		}
	}

	switch len(found) {
	case settings.EmptyLength:
		return nil
	case singleMember:
		return found[elementMember]
	default:
		return newShape(shapeUnion, joinedNames(found, unionSeparator), found...)
	}
}

func plainField(name string, held *shape) *field {
	return &field{
		shape: held, name: name, optional: false, readonly: false, private: false, numeric: false, method: false,
		computed: false, inferred: false,
	}
}

// obligateSetters records that a value does not get a type through which a set of it can be
// given a value that the set refuses.
func (prover *prover) obligateSetters(declared *shape, stored value, where place) {
	prover.obligateInstanceSetters(declared, where)

	if !prover.analyzer.asksInSetters && !prover.analyzer.hasUntypedSetters() {
		return
	}

	search := setterSearch{analyzer: prover.analyzer, seen: map[shapePair]bool{}}

	lost := prover.lostSetter(&search, declared, stored, map[visitedValue]bool{})
	if lost == nil {
		lost = prover.lostUntyped(&search, declared, where.node)
	}

	if lost != nil {
		prover.obligateUnknown(lost.shape, where,
			"what the set of "+lost.name+" gets through the type "+declared.name)
	}
}

// obligateInstanceSetters is obligateSetters for a new instance that stands only in an argument: what
// the callee writes into it reaches a set whose condition the parameter does not show.
func (prover *prover) obligateInstanceSetters(declared *shape, where place) {
	if where.node == nil || where.path != "" || !isArgument(where.node) ||
		skipOuter(where.node).Kind != shimast.KindNewExpression || declared.kind != shapeObject {
		return
	}

	class := prover.analyzer.classNamed(calleeOf(skipOuter(where.node)))
	if class == nil {
		return
	}

	for _, member := range class.Members() {
		if name, known := prover.analyzer.fieldName(member); known && isSetter(member) {
			prover.obligateInstanceSetter(name, declared, where)
		}
	}
}

func isSetter(member *shimast.Node) bool {
	return member.Kind == shimast.KindSetAccessor && !isStatic(member)
}

func isArgument(node *shimast.Node) bool {
	return (node.Parent.Kind == shimast.KindCallExpression || node.Parent.Kind == shimast.KindNewExpression) &&
		slices.Contains(node.Parent.Arguments(), node)
}

func (prover *prover) obligateInstanceSetter(name string, declared *shape, where place) {
	own := prover.instanceType(skipOuter(where.node))
	if own == nil {
		return
	}

	shown, asked := fieldNamed(declared.fields, name), fieldNamed(own.fields, name)
	if shown == nil || asked == nil || shown.readonly || !prover.analyzer.hasConditions(asked.shape) ||
		prover.analyzer.fulfils(shown.shape, asked.shape, map[shapePair]bool{}) {
		return
	}

	prover.obligateUnknown(asked.shape, where, "what the set of "+asked.name+" gets through the parameter")
}

// lostUntyped is lostSetter for an expression whose object is a literal or a class.
func (prover *prover) lostUntyped(search *setterSearch, declared *shape, stored *shimast.Node) *field {
	if !prover.analyzer.hasUntypedSetters() || stored == nil {
		return nil
	}

	made := untypedSearch{analyzer: prover.analyzer, known: map[*shimchecker.Type]*shape{}}

	own := made.partOf(prover.analyzer.checker.GetTypeAtLocation(skipOuter(stored)))
	if own == nil {
		return nil
	}

	return search.lost(declared, own)
}

// obligateAddedSetters is obligateSetters for what a list or a collection gets.
func (prover *prover) obligateAddedSetters(element *shape, added value, where place) {
	if spread, found := prover.spreads[where.node]; found {
		prover.obligateSetters(arrayShape(element), spread, where)

		return
	}

	prover.obligateSetters(element, added, where)
}

// lostSetter is a set for whose condition a type does not ask, in a value or in a part of a
// literal, or nil.
func (prover *prover) lostSetter(
	search *setterSearch, declared *shape, stored value, visited map[visitedValue]bool,
) *field {
	if own := prover.typeOfHeld(stored); own != nil {
		return search.lost(declared, own)
	}

	switch {
	case !firstVisit(visited, stored):
		return nil
	case stored.object != nil && stored.object.isLiteral:
		return prover.lostInLiteral(search, declared, stored.object, visited)
	case stored.array != nil && stored.array.snapshot.literal:
		return prover.lostInList(search, declared, stored.array.snapshot.parts, visited)
	default:
		return nil
	}
}

// typeOfHeld is the type that a value has itself, or nil: a literal shows its parts instead.
func (prover *prover) typeOfHeld(stored value) *shape {
	own := ownShapeOf(stored)
	if own == nil && stored.source != nil && !stored.isKnown() {
		return prover.objectType(stored.source)
	}

	return own
}

// lostInList is lostSetter for the elements of an array literal. The position of an element
// behind a spread is not known, so each member of a tuple can get it.
func (prover *prover) lostInList(
	search *setterSearch, declared *shape, parts []arrayPart, visited map[visitedValue]bool,
) *field {
	inner, _ := optionalInner(declared)
	if !inner.isList() {
		return nil
	}

	known := inner.kind == shapeTuple
	for position, part := range parts {
		held, targets := part.held(), inner.members
		known = known && part.spread == nil && position < len(targets)

		switch {
		case part.spread != nil:
			held, targets = arrayOf(part.spread), []*shape{inner}
		case known:
			targets = targets[position : position+singleMember]
		default:
		}

		if lost := prover.lostInPart(search, targets, held, visited); lost != nil {
			return lost
		}
	}

	return nil
}

// lostInPart is lostSetter for a value that can get each of several types.
func (prover *prover) lostInPart(
	search *setterSearch, targets []*shape, held value, visited map[visitedValue]bool,
) *field {
	for _, target := range targets {
		if lost := prover.lostSetter(search, target, held, visited); lost != nil {
			return lost
		}
	}

	return nil
}

// lostInLiteral is lostSetter for the parts of a literal.
func (prover *prover) lostInLiteral(
	search *setterSearch, declared *shape, stored *objectValue, visited map[visitedValue]bool,
) *field {
	inner, _ := optionalInner(declared)
	for _, part := range stored.literal {
		if target, found := inner.field(part.name); found {
			if lost := prover.lostSetter(search, target.shape, part.value, visited); lost != nil {
				return lost
			}
		}
	}

	return nil
}

// setterSearch looks for a set of one type for whose condition another type does not ask.
type setterSearch struct {
	analyzer *Analyzer
	seen     map[shapePair]bool
}

func (search *setterSearch) lost(target, source *shape) *field {
	pair := shapePair{target: target, source: source}
	if target == source || search.seen[pair] {
		return nil
	}

	search.seen[pair] = true

	if targets, sources := flattened(target), flattened(source); max(len(targets), len(sources)) > singleMember {
		return search.lostInUnion(targets, sources)
	}

	return search.lostInOne(target, source)
}

// lostInOne is lost for two types that are no unions.
func (search *setterSearch) lostInOne(target, source *shape) *field {
	switch {
	case isObjectOrParts(target) && isObjectOrParts(source):
		return search.lostInFields(target, source)
	case target.isList() && source.isList() && target.kind != shapeTuple:
		// Every member of a tuple is an element of an array.
		return search.lostInUnion(target.members, source.members)
	case target.kind == source.kind:
		return search.lostInMembers(target.members, source.members)
	default:
		return nil
	}
}

// lostInMembers compares each member with the one at the same place.
func (search *setterSearch) lostInMembers(targets, sources []*shape) *field {
	for index := range min(len(targets), len(sources)) {
		if lost := search.lost(targets[index], sources[index]); lost != nil {
			return lost
		}
	}

	return nil
}

// lostInUnion compares each member with each: one that the other type has too loses nothing.
func (search *setterSearch) lostInUnion(targets, sources []*shape) *field {
	others := slices.DeleteFunc(slices.Clone(sources), func(source *shape) bool {
		return slices.Contains(targets, source)
	})

	for _, source := range others {
		for _, target := range targets {
			if lost := search.lost(target, source); lost != nil {
				return lost
			}
		}
	}

	return nil
}

func (search *setterSearch) lostInFields(target, source *shape) *field {
	targets := objectParts(target)

	for _, part := range objectParts(source) {
		if lost := search.lostInPart(targets, part); lost != nil {
			return lost
		}
	}

	return nil
}

// lostInPart looks for a set of one object type, and in the types of its fields.
func (search *setterSearch) lostInPart(targets []*shape, part *shape) *field {
	for _, setter := range part.setters {
		if search.losesSetter(targets, setter) {
			return setter
		}
	}

	for _, held := range part.fields {
		if lost := search.lostInField(targets, held); lost != nil {
			return lost
		}
	}

	return nil
}

// objectParts are the object types of an intersection whose fields are not all known, or the one
// object type.
func objectParts(current *shape) []*shape {
	if current.kind != shapeIntersection {
		return []*shape{current}
	}

	var parts []*shape
	for _, member := range current.members {
		parts = append(parts, objectParts(member)...)
	}

	return parts
}

// isObjectOrParts reports whether a type is an object type or an intersection.
func isObjectOrParts(current *shape) bool {
	return current.kind == shapeObject || current.kind == shapeIntersection
}

func (search *setterSearch) lostInField(targets []*shape, held *field) *field {
	for _, target := range targets {
		if written, found := target.field(held.name); found {
			if lost := search.lost(written.shape, held.shape); lost != nil {
				return lost
			}
		}
	}

	return nil
}

// losesSetter reports whether an object type lets code write a field without the condition that
// a set of the object asks for. One part of an intersection that asks for it is enough.
func (search *setterSearch) losesSetter(targets []*shape, setter *field) bool {
	keeps := func(target *shape) bool {
		written, found := target.field(setter.name)

		return fieldNamed(target.setters, setter.name) != nil ||
			found && search.analyzer.fulfils(written.shape, setter.shape, map[shapePair]bool{})
	}

	return !slices.ContainsFunc(targets, keeps) && slices.ContainsFunc(targets, func(target *shape) bool {
		written, found := target.field(setter.name)

		return found && !written.readonly
	})
}
