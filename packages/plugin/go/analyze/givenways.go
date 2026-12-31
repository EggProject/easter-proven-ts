package analyze

import "slices"

// The values from outside stand in an index by their ways, so that a view finds the values that
// can be its owner (leadsTo) without asking every value of the same root. A program that reads
// ten fields of a value of a recursive type has a value for every pair of them, and each asked
// all others.

// wayRelation is how the way of a value has to stand to the way that is asked for.
type wayRelation int

const (
	// isAnyWay takes every value of a root.
	isAnyWay wayRelation = iota
	// isUnnamedWay takes the ways with a member whose name is not known: each can be every name.
	isUnnamedWay
	// isSameWay takes the values at the end of a way.
	isSameWay
	// isBehindWay takes the values at the end of a way and behind it.
	isBehindWay
	// isDeepWay takes the values that stand for everything behind a way.
	isDeepWay
)

// wayKey is a place in the index of the values from outside.
type wayKey struct {
	root     any
	steps    string
	relation wayRelation
}

func (origin *givenOrigin) wayKey(steps []string, relation wayRelation) wayKey {
	return wayKey{root: origin.root, steps: keyOf(steps), relation: relation}
}

func (origin *givenOrigin) hasUnnamedStep() bool { return slices.Contains(origin.steps, anyMember) }

// eachStart runs an act for the start of a way and for each longer part of it before its end.
func (origin *givenOrigin) eachStart(act func(steps []string)) {
	for length := range origin.steps {
		act(origin.steps[:length])
	}
}

// keysOf are the places of the index in which a value stands.
func (origin *givenOrigin) keysOf() []wayKey {
	keys := []wayKey{origin.wayKey(nil, isAnyWay)}
	if origin.hasUnnamedStep() {
		return append(keys, origin.wayKey(nil, isUnnamedWay))
	}

	keys = append(keys, origin.wayKey(origin.steps, isSameWay), origin.wayKey(origin.steps, isBehindWay))
	origin.eachStart(func(steps []string) { keys = append(keys, origin.wayKey(steps, isBehindWay)) })

	if origin.isDeep {
		keys = append(keys, origin.wayKey(origin.steps, isDeepWay))
	}

	return keys
}

// keysLedTo are the places of the index with every value of the same root to which a way can lead
// (leadsTo). None of them has a value of another one.
func (origin *givenOrigin) keysLedTo() []wayKey {
	if origin.hasUnnamedStep() {
		return []wayKey{origin.wayKey(nil, isAnyWay)}
	}

	relation := isSameWay
	if origin.isDeep {
		relation = isBehindWay
	}

	keys := []wayKey{origin.wayKey(nil, isUnnamedWay), origin.wayKey(origin.steps, relation)}
	origin.eachStart(func(steps []string) { keys = append(keys, origin.wayKey(steps, isDeepWay)) })

	return keys
}

// waysAt is the cell of a place in the index.
func (flow *programFlow) waysAt(key wayKey) *valueCell {
	cell, found := flow.given.families[key]
	if !found {
		cell = newCell()
		flow.given.families[key] = cell
	}

	return cell
}

// memberWay is a place in the index of the members of the values from outside.
type memberWay struct {
	name string
	way  wayKey
}

// membersAt holds the values at a place of the index that have a member of a name, because something
// writes it. A view of a member asks only them: nearly every other value has nothing under the name, and a
// cell of its own for each of these took a third of the work.
func (flow *programFlow) membersAt(key memberWay) *valueCell {
	cell, found := flow.given.members[key]
	if !found {
		cell = newCell()
		flow.given.members[key] = cell
	}

	return cell
}
