package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// runIndex finds the edges of a call graph by the code that they run and by the place of
// the call, in the order of the program, so that every run gives the same messages.
type runIndex struct {
	graph *callGraph
	// callers and sites have the edges that the graph has one by one.
	callers map[*shimast.Node][]graphRun
	sites   map[*shimast.Node][]graphRun
	// sharedCallers and sharedSites have the shared ones. They become single edges only
	// where somebody asks for them.
	sharedCallers map[*shimast.Node][]sharedRun
	sharedSites   map[*shimast.Node][]sharedRun
	// foundCallers and foundSites remember the answers.
	foundCallers map[*shimast.Node][]graphRun
	foundSites   map[*shimast.Node][]graphRun
}

// newRunIndex reads the edges of a graph without those that leaveOut accepts.
func newRunIndex(graph *callGraph, leaveOut func(run graphRun) bool) *runIndex {
	index := &runIndex{
		graph: graph, callers: map[*shimast.Node][]graphRun{}, sites: map[*shimast.Node][]graphRun{},
		sharedCallers: map[*shimast.Node][]sharedRun{}, sharedSites: map[*shimast.Node][]sharedRun{},
		foundCallers: map[*shimast.Node][]graphRun{}, foundSites: map[*shimast.Node][]graphRun{},
	}

	for _, runs := range graph.runs {
		for _, run := range slices.DeleteFunc(slices.Clone(runs), leaveOut) {
			index.callers[run.code] = append(index.callers[run.code], run)
			index.sites[run.site] = append(index.sites[run.site], run)
		}
	}

	for _, runs := range graph.shared {
		for _, shared := range runs {
			index.sharedCallers[shared.runs.place] = append(index.sharedCallers[shared.runs.place], shared)
			index.sharedSites[shared.site] = append(index.sharedSites[shared.site], shared)
		}
	}

	return index
}

// callersOf are the edges that run a code.
func (index *runIndex) callersOf(code *shimast.Node) []graphRun {
	if runs, found := index.foundCallers[code]; found {
		return runs
	}

	runs := slices.Clone(index.callers[code])

	for place, group := range index.graph.places {
		if group.known[code] {
			for _, shared := range index.sharedCallers[place] {
				runs = append(runs, index.graph.edge(shared, code))
			}
		}
	}

	runs = onlyOnce(runs)
	slices.SortStableFunc(runs, func(left, right graphRun) int { return index.graph.order(left.site, right.site) })
	index.foundCallers[code] = runs

	return runs
}

// runsAt are the edges of the call at a place.
func (index *runIndex) runsAt(site *shimast.Node) []graphRun {
	if runs, found := index.foundSites[site]; found {
		return runs
	}

	runs := slices.Clone(index.sites[site])

	for _, shared := range index.sharedSites[site] {
		for _, code := range shared.runs.codes {
			runs = append(runs, index.graph.edge(shared, code))
		}
	}

	runs = onlyOnce(runs)
	slices.SortStableFunc(runs, func(left, right graphRun) int { return index.graph.order(left.code, right.code) })
	index.foundSites[site] = runs

	return runs
}

// onlyOnce leaves out an edge that the graph has more than once.
func onlyOnce(runs []graphRun) []graphRun {
	known := map[graphRun]bool{}

	return slices.DeleteFunc(runs, func(run graphRun) bool {
		isKnown := known[run]
		known[run] = true

		return isKnown
	})
}
