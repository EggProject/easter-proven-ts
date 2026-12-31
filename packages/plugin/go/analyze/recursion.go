package analyze

import (
	"iter"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// recursivePart is a strongly connected part of the call graph: codes that can
// run each other again and again.
type recursivePart struct {
	codes []*shimast.Node
	// runs are the edges between the codes, in the order of the source.
	runs []graphRun
}

// findParts finds the strongly connected parts of the graph.
func (graph *callGraph) findParts() {
	finished := map[*shimast.Node]bool{}
	isFinished := func(code *shimast.Node) bool { return finished[code] }

	for _, start := range graph.runningCodes() {
		if finished[start] {
			continue
		}

		searchComponents(start, graph.nextOf, isFinished, func(component []*shimast.Node) {
			for _, code := range component {
				finished[code] = true
			}

			graph.addPart(slices.DeleteFunc(slices.Clone(component), graph.isSharedPlace))
		})
	}

	slices.SortFunc(graph.inOrder, func(left, right *recursivePart) int {
		return graph.order(left.runs[settings.FirstElement].site, right.runs[settings.FirstElement].site)
	})
}

// addPart keeps a part whose codes can run themselves again.
func (graph *callGraph) addPart(codes []*shimast.Node) {
	slices.SortFunc(codes, graph.order)

	part := &recursivePart{codes: codes, runs: graph.runsBetween(codes)}
	if len(part.runs) == settings.EmptyLength {
		return
	}

	slices.SortStableFunc(part.runs, func(left, right graphRun) int { return graph.order(left.site, right.site) })
	graph.inOrder = append(graph.inOrder, part)

	for _, code := range codes {
		graph.parts[code] = part
	}
}

// runsBetween are the edges between some codes.
func (graph *callGraph) runsBetween(codes []*shimast.Node) []graphRun {
	inside := map[*shimast.Node]bool{}
	for _, code := range codes {
		inside[code] = true
	}

	var between []graphRun

	for _, code := range codes {
		if graph.runsOneOf(code, inside) {
			between = append(between, slices.DeleteFunc(graph.runsOf(code), func(run graphRun) bool {
				return !inside[run.code]
			})...)
		}
	}

	return between
}

// runsOneOf reports whether a code has an edge to one of some codes. Most codes are alone in
// their part and do not run themselves, so all their edges are not listed for the answer.
func (graph *callGraph) runsOneOf(from *shimast.Node, inside map[*shimast.Node]bool) bool {
	return slices.ContainsFunc(graph.runs[from], func(run graphRun) bool { return inside[run.code] }) ||
		slices.ContainsFunc(graph.shared[from], func(shared sharedRun) bool {
			return slices.ContainsFunc(shared.runs.codes, func(code *shimast.Node) bool { return inside[code] })
		})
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
// has a size that falls. A closure that gets too large is undecided. It has a change for
// every two codes of a long circle, so everyCircleFalls decides the usual parts before.
func alwaysFalls(changes []*sizeChange) bool {
	if everyCircleFalls(changes) {
		return true
	}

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

// everyCircleFalls decides the size-change principle for the parts in which each size keeps
// its place, in a time that follows their size: when no call of a circle raises a size, a
// chain that never ends makes only finitely many of the calls that lower it. So these calls
// are taken out, and what is left has to have no circle, or a further size for each one. The
// general form of this method is that of Ben-Amram and Lee, Program termination analysis in
// polynomial time (https://doi.org/10.1145/1180475.1180480). It finds less than the closure,
// and never something that the closure refutes.
func everyCircleFalls(changes []*sizeChange) bool {
	for _, circle := range circlesOf(changes) {
		left := withoutFallingCalls(circle)
		if len(left) == len(circle) || !everyCircleFalls(left) {
			return false
		}
	}

	return true
}

// circlesOf are the changes inside of each strongly connected part.
func circlesOf(changes []*sizeChange) [][]*sizeChange {
	next := map[*shimast.Node][]*shimast.Node{}
	codes := make([]*shimast.Node, len(changes))

	for index, change := range changes {
		codes[index] = change.from
		next[change.from] = append(next[change.from], change.into)
	}

	parts := partsOfCalls(codes, next)
	circles := make([][]*sizeChange, len(parts))

	for _, change := range changes {
		if part := parts[change.from]; part == parts[change.into] {
			circles[part] = append(circles[part], change)
		}
	}

	return slices.DeleteFunc(circles, func(circle []*sizeChange) bool { return len(circle) == settings.EmptyLength })
}

// partsOfCalls are the numbers of the strongly connected parts that some codes and the calls
// between them make, from 0 on.
func partsOfCalls(codes []*shimast.Node, next map[*shimast.Node][]*shimast.Node) map[*shimast.Node]int {
	parts := map[*shimast.Node]int{}
	count := settings.EmptyLength
	isDone := func(code *shimast.Node) bool {
		_, found := parts[code]

		return found
	}
	number := func(component []*shimast.Node) {
		for _, code := range component {
			parts[code] = count
		}

		count++
	}

	for _, start := range codes {
		if !isDone(start) {
			searchComponents(start, func(code *shimast.Node) iter.Seq[*shimast.Node] {
				return slices.Values(next[code])
			}, isDone, number)
		}
	}

	return parts
}

// withoutFallingCalls leaves out the calls that lower a size that no call of the circle
// raises.
func withoutFallingCalls(circle []*sizeChange) []*sizeChange {
	var kept []changeArc

	for arc := range circle[settings.FirstElement].arcs {
		if arc.from == arc.into && !slices.ContainsFunc(circle, func(change *sizeChange) bool {
			_, found := change.arcs[arc]

			return !found
		}) {
			kept = append(kept, arc)
		}
	}

	return slices.DeleteFunc(slices.Clone(circle), func(change *sizeChange) bool {
		return slices.ContainsFunc(kept, func(arc changeArc) bool { return change.arcs[arc] })
	})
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
