package analyze

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callGraph says which code of the project can run which other code of it. A
// code is a function with a body, a class (its constructor together with the
// initializers of its fields) or a file (its top level).
//
// The graph follows the values themselves and not their types (programFlow), so
// any and an assertion hide no call. An edge that is missing would hide an
// endless recursion, so there are three answers for every call: the codes it can
// run, "nothing of the project", or an undecided call, which is CP200.
//
// A value that code outside of the project hands to a parameter is the duty of
// that code: calling it is no undecided call, but every function of the project
// that is given to it can be called at once and is an edge.
//
// Entry points for other analyses, all filled when newCallGraph returns:
//   - runner(node): the code that runs a node.
//   - runs[code]: the edges that start from a code, in the order of the source.
//   - reaches(from, wanted): whether a code can run, over any number of edges, a
//     code that wanted accepts.
//   - component(code): the strongly connected part of a code, nil without one.
//   - undecided: the calls whose target or whose end is not known.
type callGraph struct {
	analyzer *Analyzer
	runs     map[*shimast.Node][]graphRun
	known    map[graphRun]bool
	// parts are the strongly connected parts by the codes in them.
	parts   map[*shimast.Node]*recursivePart
	files   map[*shimast.SourceFile]int
	reasons map[undecidedPlace]bool
	// shared are the edges that many places have in the same way, by the code that they
	// start from.
	shared      map[*shimast.Node][]sharedRun
	knownShared map[sharedRun]bool
	places      map[*shimast.Node]*sharedRuns
	inOrder     []*recursivePart
	// calls is what a place calls beside its edges.
	calls map[*shimast.Node]*placeCalls
	// listed are the functions of the library that end, and methods their names. Each is filled when somebody
	// asks for it.
	listed  map[string]endingFunction
	methods map[string]bool
	// once are the calls that raise an event once for each object, with the code that makes the
	// only object of the call (repeats).
	once map[*shimast.Node]*shimast.Node
	// leaving are the reactions of own elements that leave the page, removals the places that take
	// elements out, and makers the codes that make or move some (repeats).
	leaving, removals, makers map[*shimast.Node]bool
	// makes are the places that make or move elements, each with the classes of these elements for this
	// of one class, when they are known.
	makes map[*shimast.Node][]func(class *shimast.Node) ([]*shimast.Node, bool)
	// turning are the functions that a page calls before its next task for a change that a call of them can
	// make again (turncounts.go).
	turning map[*shimast.Node]bool
	// defined are the classes of the own elements.
	defined []*shimast.Node
	// rewritten are the functions and classes of a module to which the program gives another value through
	// the object of the module (rewriteMember).
	rewritten map[*shimast.Symbol]bool
	// undecided are in the order in which they were found.
	undecided []undecidedCall
}

// undecidedPlace is a reason at a place, which is recorded once.
type undecidedPlace struct {
	site   *shimast.Node
	reason string
}

// sharedRuns are codes that every place of some shared edges can run.
type sharedRuns struct {
	// place stands for all of these edges in the search for strongly connected parts.
	place *shimast.Node
	known map[*shimast.Node]bool
	codes []*shimast.Node
	// outer are the shared edges that run these codes too.
	outer []*sharedRuns
}

func newSharedRuns() *sharedRuns {
	return &sharedRuns{place: new(shimast.Node), codes: nil, known: map[*shimast.Node]bool{}, outer: nil}
}

func (runs *sharedRuns) add(code *shimast.Node) {
	if !runs.known[code] {
		runs.known[code] = true
		runs.codes = append(runs.codes, code)

		for _, outer := range runs.outer {
			outer.add(code)
		}
	}
}

// join adds the codes, also the later ones, to other shared edges. Nobody joins the same two again.
func (runs *sharedRuns) join(outer *sharedRuns) {
	if runs != outer {
		runs.outer = append(runs.outer, outer)
		for _, code := range runs.codes {
			outer.add(code)
		}
	}
}

// sharedRun is one edge to each of some codes.
type sharedRun struct {
	from *shimast.Node
	site *shimast.Node
	runs *sharedRuns
	// isCall says that site is a call or a new expression that runs the codes itself.
	isCall bool
}

// edge is the edge of a shared one to one of its codes.
func (graph *callGraph) edge(shared sharedRun, code *shimast.Node) graphRun {
	isDirect := shared.isCall && graph.analyzer.givesByPosition(shared.site, code)

	return graphRun{from: shared.from, code: code, site: shared.site, direct: isDirect}
}

// graphRun is an edge of the graph: from can run code at site.
type graphRun struct {
	from *shimast.Node
	code *shimast.Node
	site *shimast.Node
	// direct says that site is a call or a new expression whose arguments go to
	// the parameters of code, position by position.
	direct bool
}

// undecidedCall is a call whose target, or whose end, is not known.
type undecidedCall struct {
	site   *shimast.Node
	reason string
	// waiting says that the call waits for the analysis of packages.
	waiting bool
}

// newCallGraph follows the values of all files of the project.
func (analyzer *Analyzer) newCallGraph() *callGraph {
	graph := newEmptyGraph(analyzer)
	files := analyzer.followedFiles()

	for index, file := range files {
		graph.files[file] = index
	}

	analyzer.newValueFlow(graph, files).follow(files)

	for _, runs := range graph.runs {
		slices.SortStableFunc(runs, func(left, right graphRun) int { return graph.order(left.site, right.site) })
	}

	slices.SortStableFunc(graph.undecided, func(left, right undecidedCall) int {
		return graph.order(left.site, right.site)
	})
	graph.findParts()

	return graph
}

// newEmptyGraph is a graph without any edge.
func newEmptyGraph(analyzer *Analyzer) *callGraph {
	return &callGraph{
		analyzer: analyzer, runs: map[*shimast.Node][]graphRun{}, known: map[graphRun]bool{},
		parts: map[*shimast.Node]*recursivePart{}, inOrder: nil, undecided: nil,
		files: map[*shimast.SourceFile]int{}, reasons: map[undecidedPlace]bool{},
		shared: map[*shimast.Node][]sharedRun{}, knownShared: map[sharedRun]bool{},
		places: map[*shimast.Node]*sharedRuns{}, calls: map[*shimast.Node]*placeCalls{}, listed: nil, methods: nil,
		once:    map[*shimast.Node]*shimast.Node{},
		leaving: map[*shimast.Node]bool{}, removals: map[*shimast.Node]bool{}, defined: nil,
		rewritten: map[*shimast.Symbol]bool{}, makers: map[*shimast.Node]bool{}, turning: map[*shimast.Node]bool{},
		makes: map[*shimast.Node][]func(class *shimast.Node) ([]*shimast.Node, bool){},
	}
}

// order compares two places of the source: by the path of the file, then by position.
func (graph *callGraph) order(left, right *shimast.Node) int {
	return cmp.Or(
		graph.files[sourceFileOf(left)]-graph.files[sourceFileOf(right)],
		left.Pos()-right.Pos(),
		left.End()-right.End(),
	)
}

// add records an edge once.
func (graph *callGraph) add(run graphRun) {
	if graph.known[run] {
		return
	}

	graph.known[run] = true
	graph.runs[run.from] = append(graph.runs[run.from], run)
}

// addShared records a shared edge once.
func (graph *callGraph) addShared(run sharedRun) {
	if !graph.knownShared[run] {
		graph.knownShared[run] = true
		graph.places[run.runs.place] = run.runs
		graph.shared[run.from] = append(graph.shared[run.from], run)
	}
}

// has reports whether the graph has an edge, also as a shared one.
func (graph *callGraph) has(run graphRun) bool {
	return graph.known[run] || graph.isShared(graph.shared[run.from], run)
}

// isShared reports whether one of some shared edges is an edge.
func (graph *callGraph) isShared(shared []sharedRun, run graphRun) bool {
	return slices.ContainsFunc(shared, func(each sharedRun) bool {
		return each.site == run.site && each.runs.known[run.code] && graph.edge(each, run.code) == run
	})
}

// nextOf are the codes that a code can run. The codes of a shared edge follow after the place
// that stands for them, so that the edges of all places to all codes are never listed.
func (graph *callGraph) nextOf(code *shimast.Node) iter.Seq[*shimast.Node] {
	if runs := graph.places[code]; runs != nil {
		return slices.Values(runs.codes)
	}

	next := make([]*shimast.Node, settings.EmptyLength, len(graph.runs[code])+len(graph.shared[code]))
	for _, run := range graph.runs[code] {
		next = append(next, run.code)
	}

	for _, shared := range graph.shared[code] {
		next = append(next, shared.runs.place)
	}

	return slices.Values(next)
}

// isSharedPlace reports whether a node only stands for the codes of shared edges.
func (graph *callGraph) isSharedPlace(node *shimast.Node) bool { return graph.places[node] != nil }

// runningCodes are the codes that run others, in the order of the source.
func (graph *callGraph) runningCodes() []*shimast.Node {
	codes := slices.Collect(maps.Keys(graph.runs))

	for code := range graph.shared {
		if _, found := graph.runs[code]; !found {
			codes = append(codes, code)
		}
	}

	slices.SortFunc(codes, graph.order)

	return codes
}

// runsOf are the edges that start from a code, in the order of the source.
func (graph *callGraph) runsOf(code *shimast.Node) []graphRun {
	shared, count := graph.shared[code], len(graph.runs[code])
	for _, each := range shared {
		count += len(each.runs.codes)
	}

	runs := append(make([]graphRun, settings.EmptyLength, count), graph.runs[code]...)

	for index, each := range shared {
		runs = graph.withShared(runs, shared[:index], each)
	}

	slices.SortStableFunc(runs, func(left, right graphRun) int { return graph.order(left.site, right.site) })

	return runs
}

// withShared adds the edges of a shared one that are neither known nor among the shared ones
// before it.
func (graph *callGraph) withShared(runs []graphRun, before []sharedRun, shared sharedRun) []graphRun {
	for _, target := range shared.runs.codes {
		run := graph.edge(shared, target)
		if !graph.known[run] && !graph.isShared(before, run) {
			runs = append(runs, run)
		}
	}

	return runs
}

// runner is the code that runs a node. The code of an inlined callback of
// forEach is the function around it: the prover executes it as a loop of that
// function. The initializer of a field belongs to the class, the name, the
// decorators and the static members of a class to the code around the class.
func (graph *callGraph) runner(node *shimast.Node) *shimast.Node {
	child := node

	for parent := node.Parent; parent != nil; child, parent = parent, parent.Parent {
		if code := graph.codeOf(parent, child); code != nil {
			return code
		}
	}

	return child
}

// codeOf is the code that parent is for its child, or nil when the code around
// parent runs the child.
func (graph *callGraph) codeOf(parent, child *shimast.Node) *shimast.Node {
	switch {
	case parent.Kind == shimast.KindPropertyDeclaration:
		if child == parent.Initializer() && !isStaticMember(parent) {
			return parent.Parent
		}

		return nil
	case !isCode(parent) || child == parent.Name() || child.Kind == shimast.KindDecorator:
		return nil
	case parent.Kind == shimast.KindConstructor:
		return parent.Parent
	case graph.isInlined(parent):
		return nil
	default:
		return parent
	}
}

// isInlined reports whether the prover executes a function as a loop of the code around it.
// One with a name can call itself, so it is a code of its own.
func (graph *callGraph) isInlined(function *shimast.Node) bool {
	return function.Name() == nil && graph.analyzer.isInlinedForEachCallback(function)
}

// isCode reports whether a node is a function with a body of its own.
func isCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindFunctionExpression, shimast.KindArrowFunction,
		shimast.KindMethodDeclaration, shimast.KindConstructor, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return node.Body() != nil
	default:
		return false
	}
}

// isStaticMember reports whether a member of a class belongs to the class itself.
func isStaticMember(member *shimast.Node) bool {
	return member.ModifierFlags()&shimast.ModifierFlagsStatic != noFlags
}

// codeName names a code in a message.
func codeName(code *shimast.Node) string {
	switch {
	case code.Kind == shimast.KindSourceFile:
		return moduleTopLevel
	case isClass(code) && code.Name() != nil:
		return "new " + code.Name().Text()
	case isClass(code):
		return "new (anonymous class)"
	default:
		return functionName(code)
	}
}

// reaches reports whether a code can run, over any number of edges, a code that
// wanted accepts. The code itself counts too.
func (graph *callGraph) reaches(from *shimast.Node, wanted func(code *shimast.Node) bool) bool {
	seen := map[*shimast.Node]bool{from: true}
	waiting := []*shimast.Node{from}

	for len(waiting) > settings.EmptyLength {
		code := waiting[settings.FirstElement]
		waiting = waiting[singleMember:]

		if wanted(code) {
			return true
		}

		waiting = append(waiting, graph.newRuns(code, seen)...)
	}

	return false
}

// newRuns are the codes that a code can run and that were not seen before. A seen place
// of shared edges has all of its codes seen.
func (graph *callGraph) newRuns(code *shimast.Node, seen map[*shimast.Node]bool) []*shimast.Node {
	wasSeen := func(next *shimast.Node) bool {
		known := seen[next]
		seen[next] = true

		return known
	}

	var found []*shimast.Node

	for _, run := range graph.runs[code] {
		if !wasSeen(run.code) {
			found = append(found, run.code)
		}
	}

	for _, shared := range graph.shared[code] {
		if !wasSeen(shared.runs.place) {
			found = appendUnless(found, shared.runs.codes, wasSeen)
		}
	}

	return found
}

// appendUnless appends the codes for which leaves is false.
func appendUnless(found, codes []*shimast.Node, leaves func(code *shimast.Node) bool) []*shimast.Node {
	for _, code := range codes {
		if !leaves(code) {
			found = append(found, code)
		}
	}

	return found
}

// component is the strongly connected part of a code, or nil when the code
// cannot run itself again.
func (graph *callGraph) component(code *shimast.Node) *recursivePart { return graph.parts[code] }

// undecide records a call whose target or whose end is not known.
func (graph *callGraph) undecide(site *shimast.Node, waiting bool, reasons ...string) {
	reason := strings.Join(reasons, "; ")
	graph.reasons[undecidedPlace{site: site, reason: reason}] = true
	graph.callsAt(site).isUndecided = true
	graph.undecided = append(graph.undecided, undecidedCall{site: site, reason: reason, waiting: waiting})
}
