package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A literal that is written where it goes into a list or a field, and that holds nothing older, leads to
// nothing that was there before. Every way that goes into it stays among newer objects, so it closes no
// cycle: a cycle would have to come back to the older object that got the literal. It makes a walk longer,
// and so it may not go in while the walk runs.

// partChanges are the places of the program that change the parts with some names.
type partChanges struct {
	// missing is the first place that can close a cycle, or nil.
	missing *obstacle
	// grown are the places that only put new objects into the parts.
	grown []*newPart
}

// unchangedFor is unchangedNames for a walk. A place that only puts new objects into the parts counts when
// it can run during the walk.
func (found *structures) unchangedFor(names []string, runs func(place *shimast.Node) bool) *obstacle {
	changes := found.changesOf(names, false)
	if changes.missing != nil {
		return changes.missing
	}

	index := slices.IndexFunc(changes.grown, func(grown *newPart) bool { return runs(grown.place.node) })
	if index < settings.FirstElement {
		return nil
	}

	return changes.grown[index].place
}

// neverRuns is for a question about cycles alone, which a new object does not close at any time.
func neverRuns(*shimast.Node) bool { return false }

// runsInLoop reports whether a place can run while a loop does. Between two rounds of a loop that waits,
// or in a generator, each code can run.
func (found *structures) runsInLoop(loop *shimast.Node) func(place *shimast.Node) bool {
	return func(place *shimast.Node) bool {
		function := outerFunction(loop)

		return function != nil && leavesStack(function) || isInside(place, loop) || found.runsAgain(place, loop)
	}
}

// runsInCalls reports whether a place can run while the calls of a part do.
func (found *structures) runsInCalls(part *recursivePart) func(place *shimast.Node) bool {
	graph := found.analyzer.recursion.graph

	return func(place *shimast.Node) bool {
		runner := graph.runner(place)

		return slices.ContainsFunc(part.codes, func(code *shimast.Node) bool {
			return leavesStack(code) ||
				graph.reaches(code, func(reached *shimast.Node) bool { return reached == runner })
		})
	}
}

// newPart is a place that only puts new objects into the parts of others.
type newPart struct {
	place *obstacle
	// open are the fields of the new objects that can hold something older. A walk that does not go through
	// them comes to nothing older.
	open []string
}

// closes reports whether a new object can lead a walk over some fields to something older.
func (part *newPart) closes(names []string) bool {
	return len(part.open) > settings.EmptyLength && slices.Contains(names, everyField) ||
		slices.ContainsFunc(part.open, func(name string) bool { return slices.Contains(names, name) })
}

// newValues are the fields through which values lead to something older, and false when a value is itself
// something older.
func (found *structures) newValues(values ...*shimast.Node) ([]string, bool) {
	var open []string

	for _, value := range values {
		fields, isNew := found.newValue(skipOuter(value))
		if !isNew && !found.arePlain(value) {
			return nil, false
		}

		open = append(open, fields...)
	}

	return open, true
}

func (found *structures) newValue(value *shimast.Node) ([]string, bool) {
	switch value.Kind {
	case shimast.KindArrayLiteralExpression:
		return found.newValues(value.Elements()...)
	case shimast.KindObjectLiteralExpression:
		return found.newObject(value.Properties())
	default:
		return nil, false
	}
}

func (found *structures) newObject(properties []*shimast.Node) ([]string, bool) {
	var open []string

	for _, property := range properties {
		name, isKnown := propertyName(property)
		if !isKnown || name == ancestorMember {
			return nil, false
		}

		if written := assignedInLiteral(property); written == nil {
			open = append(open, name)
		} else if fields, isNew := found.newValues(written); isNew {
			open = append(open, fields...)
		} else {
			open = append(open, name)
		}
	}

	return open, true
}

// newPartOf is what the call of a method puts into its list, or nil when something older can be among it.
func (found *structures) newPartOf(growth *shimast.Node) *newPart {
	if growth.Kind != shimast.KindCallExpression {
		return nil
	}

	open, isNew := found.newValues(valuesGiven(growth)...)
	if !isNew {
		return nil
	}

	return &newPart{place: &obstacle{node: growth, reason: changesPartList}, open: open}
}

// putsOnlyNew reports whether the call of a method puts only new objects into its list, and none that leads
// over some fields to something older.
func (found *structures) putsOnlyNew(growth *shimast.Node, names []string) bool {
	part := found.newPartOf(growth)

	return part != nil && !part.closes(names)
}

// firstClosing is the first of some places whose new objects can close a cycle over some fields, or nil.
func firstClosing(parts []*newPart, names []string) *obstacle {
	index := slices.IndexFunc(parts, func(part *newPart) bool { return part.closes(names) })
	if index < settings.FirstElement {
		return nil
	}

	return parts[index].place
}

// newPartBy is newPartOf for an assignment to a field.
func (found *structures) newPartBy(access *shimast.Node) *newPart {
	value := assignedValue(access)
	if value == nil {
		return nil
	}

	open, isNew := found.newValues(value)
	if !isNew {
		return nil
	}

	return &newPart{place: &obstacle{node: access, reason: writesPart}, open: open}
}
