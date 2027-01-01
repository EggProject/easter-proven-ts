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
	return found.unchangedBut(nil, names, runs)
}

// unchangedBut is unchangedFor for a loop that puts the parts of its elements into its list itself: the
// emitted code counted them when the loop began.
func (found *structures) unchangedBut(
	loop *shimast.Node, names []string, runs func(place *shimast.Node) bool,
) *obstacle {
	changes := found.changesOf(names, false)
	if changes.missing != nil {
		return changes.missing
	}

	index := slices.IndexFunc(changes.grown, func(grown *newPart) bool {
		return runs(grown.place.node) && (loop == nil || grown.loop != loop || found.runsAgain(loop, loop))
	})
	if index < settings.FirstElement {
		return nil
	}

	return changes.grown[index].place
}

// atNoTime is for a question about cycles alone, which a new object does not close at any time.
func atNoTime(*shimast.Node) bool { return false }

// atAnyTime is for a question that a new object answers differently too.
func atAnyTime(*shimast.Node) bool { return true }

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
	// loop is the walk whose list gets parts of its own elements, or nil. lower are the fields over
	// which these are reached.
	loop  *shimast.Node
	lower []string
}

// closes reports whether a new object can lead a walk over some fields to something older. reached are
// all fields through which the lists of the walk go.
func (part *newPart) closes(names, reached []string) bool {
	if part.loop != nil {
		return slices.ContainsFunc(part.lower, func(name string) bool { return !isWalked(names, name) })
	}

	return part.leadsOver(reached)
}

func (part *newPart) leadsOver(names []string) bool {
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
	case shimast.KindIdentifier:
		return found.newConstant(value)
	default:
		return nil, false
	}
}

// newConstant is newValue for a variable that nothing named since its object was made. The object is then
// as one that is written in the place of the name.
func (found *structures) newConstant(name *shimast.Node) ([]string, bool) {
	symbol := found.analyzer.variableOf(name)
	if !isDeclaredOnce(symbol) || symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration ||
		!found.leavesLater(name, symbol.ValueDeclaration()) {
		return nil, false
	}

	value := skipOuter(symbol.ValueDeclaration().Initializer())
	// An object that the value names can have got something since then.
	if hasPart(value, func(part *shimast.Node) bool {
		return part.Kind == shimast.KindIdentifier && found.namesNewObject(part)
	}) {
		return nil, false
	}

	return found.newValue(value)
}

func (found *structures) namesNewObject(name *shimast.Node) bool {
	_, isNew := found.newConstant(name)

	return isNew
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

	return &newPart{place: &obstacle{node: growth, reason: changesPartList}, open: open, loop: nil, lower: nil}
}

// putsOnlyNew reports whether the call of a method puts only new objects into its list, and none that leads
// over some fields to something older.
func (found *structures) putsOnlyNew(growth *shimast.Node, names []string) bool {
	part := found.newPartOf(growth)

	return part != nil && !part.leadsOver(names)
}

// firstClosing is the first of some places whose objects can close a cycle over some fields, or nil.
func firstClosing(parts []*newPart, names, reached []string) *obstacle {
	index := slices.IndexFunc(parts, func(part *newPart) bool { return part.closes(names, reached) })
	if index < settings.FirstElement {
		return nil
	}

	return parts[index].place
}

// lowerPartOf is what a walk puts back into its own list, when all of it are parts of elements of this
// list, or nil. The object whose field holds the list led to each of these parts before, so nothing gets
// a new way to itself: an edge to what a node already reaches keeps a graph free of cycles.
func (found *structures) lowerPartOf(growth *shimast.Node) *newPart {
	if growth.Kind != shimast.KindCallExpression {
		return nil
	}

	list := found.analyzer.variableOf(skipOuter(growth.Expression()).Expression())
	if list == nil {
		return nil
	}

	for outer := growth.Parent; outer != nil && !shimast.IsFunctionLike(outer); outer = outer.Parent {
		if walked := found.walkAround(growth, outer); walked != nil &&
			found.analyzer.valueSymbol(walked.variable) == list {
			return &newPart{
				place: &obstacle{node: growth, reason: changesPartList}, open: nil, loop: outer, lower: walked.names,
			}
		}
	}

	return nil
}

// walkAround is the walk over a list whose rounds run a place, or nil.
func (found *structures) walkAround(place, loop *shimast.Node) *loopWalk {
	if !isLoop(loop) || !isInside(place, loop.Statement()) {
		return nil
	}

	return found.walkedList(loop)
}

func (found *structures) putsOnlyLower(growth *shimast.Node, names []string) bool {
	part := found.lowerPartOf(growth)

	return part != nil && !part.closes(names, names)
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

	return &newPart{place: &obstacle{node: access, reason: writesPart}, open: open, loop: nil, lower: nil}
}
