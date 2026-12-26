package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callGraph says which code of the project can run which other code of it. A
// code is a function with a body, a class (its constructor together with the
// initializers of its fields) or a file (its top level).
//
// The graph follows the values themselves and not their types (valueFlow), so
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
	runs     map[*shimast.Node][]codeRun
	known    map[codeRun]bool
	// parts are the strongly connected parts by the codes in them.
	parts     map[*shimast.Node]*recursivePart
	files     map[*shimast.SourceFile]int
	inOrder   []*recursivePart
	undecided []undecidedCall
}

// codeRun is an edge of the graph: from can run code at site.
type codeRun struct {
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
	graph := &callGraph{
		analyzer: analyzer, runs: map[*shimast.Node][]codeRun{}, known: map[codeRun]bool{},
		parts: map[*shimast.Node]*recursivePart{}, inOrder: nil, undecided: nil,
		files: map[*shimast.SourceFile]int{},
	}

	var files []*shimast.SourceFile

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) && !file.IsDeclarationFile {
			graph.files[file] = len(files)
			files = append(files, file)
		}
	}

	analyzer.newValueFlow(graph, files).follow(files)

	for _, runs := range graph.runs {
		slices.SortStableFunc(runs, func(left, right codeRun) int { return graph.order(left.site, right.site) })
	}

	slices.SortStableFunc(graph.undecided, func(left, right undecidedCall) int {
		return graph.order(left.site, right.site)
	})
	graph.findParts()

	return graph
}

// order compares two places of the source: by file, then by position.
func (graph *callGraph) order(left, right *shimast.Node) int {
	return cmp.Or(
		graph.files[sourceFileOf(left)]-graph.files[sourceFileOf(right)],
		left.Pos()-right.Pos(),
		left.End()-right.End(),
	)
}

// add records an edge once.
func (graph *callGraph) add(run codeRun) {
	if graph.known[run] {
		return
	}

	graph.known[run] = true
	graph.runs[run.from] = append(graph.runs[run.from], run)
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
	case graph.analyzer.isInlinedForEachCallback(parent):
		return nil
	default:
		return parent
	}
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

// isAsync reports whether a function is async.
func isAsync(function *shimast.Node) bool {
	return function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags
}

// isGenerator reports whether a function is a generator.
func isGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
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

// newRuns are the codes that a code can run and that were not seen before.
func (graph *callGraph) newRuns(code *shimast.Node, seen map[*shimast.Node]bool) []*shimast.Node {
	var found []*shimast.Node

	for _, run := range graph.runs[code] {
		if !seen[run.code] {
			seen[run.code] = true
			found = append(found, run.code)
		}
	}

	return found
}

// component is the strongly connected part of a code, or nil when the code
// cannot run itself again.
func (graph *callGraph) component(code *shimast.Node) *recursivePart { return graph.parts[code] }

// undecide records a call whose target or whose end is not known.
func (graph *callGraph) undecide(site *shimast.Node, waiting bool, reasons ...string) {
	graph.undecided = append(graph.undecided, undecidedCall{
		site: site, reason: strings.Join(reasons, "; "), waiting: waiting,
	})
}
