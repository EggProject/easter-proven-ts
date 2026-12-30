package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A set can take a type with a condition that its get does not have (TypeScript 5.1), so the
// type of the field, which is that of the get, does not show what a write asks for. An object
// with such a set that gets a weaker type, { price: number }, can be written through it with a
// value that the set refuses.

// askingSetters are the fields among the members of a class or an object type whose set asks for
// more than the field shows.
func (analyzer *Analyzer) askingSetters(resolved *shape, members []*shimast.Node) []*field {
	var setters []*field

	for _, member := range members {
		if member.Kind != shimast.KindSetAccessor || member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags {
			continue
		}

		if setter := analyzer.askingSetter(resolved, member); setter != nil {
			setters = append(setters, setter)
		}
	}

	analyzer.asksInSetters = analyzer.asksInSetters || len(setters) > settings.EmptyLength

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

	return &field{
		shape: taken, name: name, optional: false, readonly: false, private: false, numeric: false, method: false,
		computed: false, inferred: false,
	}
}

// obligateSetters records that a value does not get a type through which a set of it can be
// given a value that the set refuses.
func (prover *prover) obligateSetters(declared *shape, stored value, where place) {
	if !prover.analyzer.asksInSetters {
		return
	}

	search := setterSearch{analyzer: prover.analyzer, seen: map[shapePair]bool{}}
	if lost := prover.lostSetter(&search, declared, stored, map[visitedValue]bool{}); lost != nil {
		prover.obligateUnknown(lost.shape, where,
			"what the set of "+lost.name+" gets through the type "+declared.name)
	}
}

// lostSetter is a set for whose condition a type does not ask, in a value or in a part of a
// literal, or nil.
func (prover *prover) lostSetter(
	search *setterSearch, declared *shape, stored value, visited map[visitedValue]bool,
) *field {
	own := ownShapeOf(stored)
	if own == nil && stored.source != nil && !stored.isKnown() {
		own = prover.objectType(stored.source)
	}

	if own != nil {
		return search.lost(declared, own)
	}

	if stored.object == nil || !stored.object.isLiteral || !firstVisit(visited, stored) {
		return nil
	}

	return prover.lostInLiteral(search, declared, stored.object, visited)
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
	targets, sources := flattened(target), flattened(source)

	switch {
	case max(len(targets), len(sources)) > singleMember:
		return search.lostInUnion(targets, sources)
	case target.kind == shapeObject && source.kind == shapeObject:
		return search.lostInFields(target, source)
	case target.kind == source.kind, target.isList() && source.isList():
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
	for _, setter := range source.setters {
		if search.losesSetter(target, setter) {
			return setter
		}
	}

	for _, held := range source.fields {
		if lost := search.lostInField(target, held); lost != nil {
			return lost
		}
	}

	return nil
}

func (search *setterSearch) lostInField(target *shape, held *field) *field {
	written, found := target.field(held.name)
	if !found {
		return nil
	}

	return search.lost(written.shape, held.shape)
}

// losesSetter reports whether an object type lets code write a field without the condition that
// a set of the object asks for.
func (search *setterSearch) losesSetter(target *shape, setter *field) bool {
	written, found := target.field(setter.name)

	return found && !written.readonly && fieldNamed(target.setters, setter.name) == nil &&
		!search.analyzer.fulfils(written.shape, setter.shape, map[shapePair]bool{})
}
