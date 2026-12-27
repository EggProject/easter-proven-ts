package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// recursivePart is a strongly connected part of the call graph: codes that can
// run each other again and again.
type recursivePart struct {
	codes []*shimast.Node
	// runs are the edges between the codes, in the order of the source.
	runs []codeRun
}

// partSearch is the state of Tarjan's algorithm: the order in which the codes
// were found, and the earliest code that each one reaches.
type partSearch struct {
	graph    *callGraph
	found    map[*shimast.Node]int
	earliest map[*shimast.Node]int
	open     map[*shimast.Node]bool
	stack    []*shimast.Node
}

// findParts finds the strongly connected parts of the graph.
func (graph *callGraph) findParts() {
	codes := graph.runningCodes()

	search := &partSearch{
		graph: graph, found: map[*shimast.Node]int{}, earliest: map[*shimast.Node]int{},
		open: map[*shimast.Node]bool{}, stack: nil,
	}

	for _, code := range codes {
		if _, visited := search.found[code]; !visited {
			search.from(code)
		}
	}

	slices.SortFunc(graph.inOrder, func(left, right *recursivePart) int {
		return graph.order(left.runs[settings.FirstElement].site, right.runs[settings.FirstElement].site)
	})
}

// from searches the codes that a code can run, and closes its part when no
// earlier code belongs to it.
func (search *partSearch) from(code *shimast.Node) {
	position := len(search.found)
	search.found[code], search.earliest[code] = position, position
	search.stack = append(search.stack, code)
	search.open[code] = true

	search.graph.eachNext(code, func(next *shimast.Node) {
		if _, visited := search.found[next]; !visited {
			search.from(next)
			search.earliest[code] = min(search.earliest[code], search.earliest[next])
		} else if search.open[next] {
			search.earliest[code] = min(search.earliest[code], search.found[next])
		}
	})

	if search.earliest[code] != position {
		return
	}

	start := slices.Index(search.stack, code)
	codes := slices.Clone(search.stack[start:])
	search.stack = search.stack[:start]

	for _, closed := range codes {
		delete(search.open, closed)
	}

	search.graph.addPart(slices.DeleteFunc(codes, search.graph.isSharedPlace))
}

// addPart keeps a part whose codes can run themselves again.
func (graph *callGraph) addPart(codes []*shimast.Node) {
	slices.SortFunc(codes, graph.order)

	part := &recursivePart{codes: codes, runs: graph.runsBetween(codes)}
	if len(part.runs) == settings.EmptyLength {
		return
	}

	slices.SortStableFunc(part.runs, func(left, right codeRun) int { return graph.order(left.site, right.site) })
	graph.inOrder = append(graph.inOrder, part)

	for _, code := range codes {
		graph.parts[code] = part
	}
}

// runsBetween are the edges between some codes.
func (graph *callGraph) runsBetween(codes []*shimast.Node) []codeRun {
	inside := map[*shimast.Node]bool{}
	for _, code := range codes {
		inside[code] = true
	}

	between := make([][]codeRun, len(codes))
	for index, code := range codes {
		between[index] = graph.runsOf(code)
	}

	return slices.DeleteFunc(slices.Concat(between...), func(run codeRun) bool { return !inside[run.code] })
}

// changeArc relates a size of a code before a call with a size of the called
// code: the second one is never larger. A parameter has two sizes, its value and
// its negated value, so a rising chain is a falling chain of the second one.
type changeArc struct {
	from, into int
}

// sizeChange is what one call, or a chain of calls, does with the sizes. An arc is
// strict when the size falls. Falling and rising arcs stand in the same graph:
// two graphs would lose which arcs belong to the same run.
type sizeChange struct {
	from, into *shimast.Node
	arcs       map[changeArc]bool
}

// followedBy is the change of two calls, one after the other.
func (change *sizeChange) followedBy(next *sizeChange) *sizeChange {
	arcs := map[changeArc]bool{}

	for first, firstStrict := range change.arcs {
		for second, secondStrict := range next.arcs {
			if first.into != second.from {
				continue
			}

			arc := changeArc{from: first.from, into: second.into}
			arcs[arc] = arcs[arc] || firstStrict || secondStrict
		}
	}

	return &sizeChange{from: change.from, into: next.into, arcs: arcs}
}

// equals reports whether two changes are the same.
func (change *sizeChange) equals(other *sizeChange) bool {
	if change.from != other.from || change.into != other.into || len(change.arcs) != len(other.arcs) {
		return false
	}

	for arc, strict := range change.arcs {
		if known, found := other.arcs[arc]; !found || known != strict {
			return false
		}
	}

	return true
}

// falls reports whether a size falls when the change is repeated.
func (change *sizeChange) falls() bool {
	for arc, strict := range change.arcs {
		if strict && arc.from == arc.into {
			return true
		}
	}

	return false
}

// alwaysFalls decides the size-change principle of Lee, Jones and Ben-Amram for
// the changes of all calls inside of one part: every endless chain of calls has a
// size that falls without an end, which the finitely many numbers and the lengths
// do not allow. By their theorem this holds exactly when, in the closure under
// composition, every change of a code to itself that equals its own repetition
// has a size that falls. A closure that gets too large is undecided.
func alwaysFalls(changes []*sizeChange) bool {
	closure := slices.Clone(changes)

	for position := settings.FirstElement; position < len(closure); position++ {
		current := closure[position]
		if current.repeatsWithoutFall() {
			return false
		}

		closure = withCompositions(closure, current, changes)
		if len(closure) > settings.SizeChangeLimit {
			return false
		}
	}

	return true
}

// repeatsWithoutFall reports whether a change of a code to itself equals its own
// repetition, and no size falls in it.
func (change *sizeChange) repeatsWithoutFall() bool {
	return change.from == change.into && !change.falls() && change.equals(change.followedBy(change))
}

// withCompositions adds the changes of a chain that goes on with one more call, when they
// are new.
func withCompositions(closure []*sizeChange, current *sizeChange, changes []*sizeChange) []*sizeChange {
	for _, next := range changes {
		if current.into != next.from {
			continue
		}

		composed := current.followedBy(next)
		if !slices.ContainsFunc(closure, composed.equals) {
			closure = append(closure, composed)
		}
	}

	return closure
}
