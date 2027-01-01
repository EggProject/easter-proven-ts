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
	// places are those of the shared edges to each code.
	places map[*shimast.Node][]*shimast.Node
	// foundCallers and foundSites remember the answers.
	foundCallers map[*shimast.Node][]graphRun
	foundSites   map[*shimast.Node][]graphRun
}

// newRunIndex reads the edges of a graph without those that leaveOut accepts.
func newRunIndex(graph *callGraph, leaveOut func(run graphRun) bool) *runIndex {
	index := &runIndex{
		graph: graph, callers: map[*shimast.Node][]graphRun{}, sites: map[*shimast.Node][]graphRun{},
		sharedCallers: map[*shimast.Node][]sharedRun{}, sharedSites: map[*shimast.Node][]sharedRun{},
		places:       map[*shimast.Node][]*shimast.Node{},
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

	index.notePlaces()

	return index
}

// notePlaces notes for each code the places of the shared edges to it. A look at every place for each code
// grew with the square of the program.
func (index *runIndex) notePlaces() {
	for place, group := range index.graph.places {
		for _, code := range group.codes {
			index.places[code] = append(index.places[code], place)
		}
	}
}

// callersOf are the edges that run a code.
func (index *runIndex) callersOf(code *shimast.Node) []graphRun {
	if runs, found := index.foundCallers[code]; found {
		return runs
	}

	runs := slices.Clone(index.callers[code])

	for _, place := range index.places[code] {
		for _, shared := range index.sharedCallers[place] {
			runs = append(runs, index.graph.edge(shared, code))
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
