package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Functions of the library that read whole trees, such as JSON.stringify: what
// code of the project gives them is read again. The recursion runs inside of the
// library, so it is an edge from the code that gives a new object to every code
// that runs on this object. An object that was there before adds no round,
// because the library finds a circle of such objects.

// flattening is the reason for a call of flat that no number limits.
const flattening = "the list can hold itself"

// readAgain adds these edges, when the values of all places are known.
func (flow *programFlow) readAgain() {
	for _, site := range flow.trees {
		codes := flow.codesAt(site)
		for _, code := range codes {
			flow.readResult(site, code, codes)
		}
	}
}

// codesAt are the codes that a call can run, each one once.
func (flow *programFlow) codesAt(site *shimast.Node) []*shimast.Node {
	var codes []*shimast.Node

	for _, run := range flow.graph.runsOf(flow.graph.runner(site)) {
		if run.site == site && !slices.Contains(codes, run.code) {
			codes = append(codes, run.code)
		}
	}

	return codes
}

// readResult adds the edges from one code to those of the codes of the same place
// that run on its result.
func (flow *programFlow) readResult(site, code *shimast.Node, codes []*shimast.Node) {
	made, found := flow.functions[code]
	if !found {
		return
	}

	tree := flow.treeOf(made.result)
	if !slices.ContainsFunc(tree.inOrder, func(held *entity) bool { return flow.isMadeBy(code, held) }) {
		return
	}

	for _, next := range codes {
		if flow.runsOn(tree, site, next) {
			flow.graph.add(graphRun{from: code, code: next, site: site, direct: false})
		}
	}
}

// runsOn reports whether a code of a place runs on what a tree holds.
func (flow *programFlow) runsOn(tree *valueTree, site, code *shimast.Node) bool {
	runs, found := flow.functions[code]

	return found && (tree.holds[runs.held] || tree.holds[flow.bounds[runs.held]] || flow.isCallbackAt(site, runs.held))
}

// valueTree is everything that a value holds, at any depth.
type valueTree struct {
	holds   map[*entity]bool
	inOrder []*entity
}

func (tree *valueTree) add(cell *valueCell) {
	for _, held := range cell.inOrder {
		switch {
		case tree.holds[held]:
		case held.kind == groupEntity:
			tree.holds[held] = true
			tree.add(held.held.cell)
		default:
			tree.holds[held] = true
			tree.inOrder = append(tree.inOrder, held)
		}
	}
}

func (flow *programFlow) treeOf(value *valueCell) *valueTree {
	tree := &valueTree{holds: map[*entity]bool{}, inOrder: nil}
	tree.add(value)

	// An owner gives the same to each entity that has its members, so one visit in the whole tree is enough.
	seen := map[*entity]bool{}

	for index := settings.FirstElement; index < len(tree.inOrder); index++ {
		flow.eachOwner(tree.inOrder[index], seen, func(owner *entity) {
			tree.add(owner.every)
			tree.add(owner.getters)
		})
	}

	return tree
}

// eachOwner tells watch of an entity, and of every entity whose members it has
// too, as they are known now.
func (flow *programFlow) eachOwner(held *entity, seen map[*entity]bool, watch func(owner *entity)) {
	if seen[held] {
		return
	}

	seen[held] = true

	watch(held)

	for _, parent := range slices.Concat(held.parents.expanded(), held.copies.expanded()) {
		flow.eachOwner(parent, seen, watch)
	}
}

// isMadeBy reports whether a code, or a code that it runs, can make an object.
func (flow *programFlow) isMadeBy(code *shimast.Node, held *entity) bool {
	if held.kind != objectEntity {
		return false
	}

	if !isClass(held.node) {
		maker := flow.graph.runner(held.node)

		return flow.graph.reaches(code, func(reached *shimast.Node) bool { return reached == maker })
	}

	constructor := constructorOf(held.node)

	return flow.graph.reaches(code, func(reached *shimast.Node) bool {
		return reached == held.node || constructor != nil && reached == constructor
	})
}

// isCallbackAt reports whether a function was given to the library at a place.
func (flow *programFlow) isCallbackAt(site *shimast.Node, function *entity) bool {
	runs, found := flow.callbacks[site]

	return found && (runs.entered[function] || runs.entered[flow.bounds[function]])
}

// flatten refuses a call of flat whose depth is no number of the source, unless
// the type of the list shows how deep it is.
func (flow *programFlow) flatten(site *shimast.Node) {
	if site.Kind != shimast.KindCallExpression || len(site.Arguments()) == settings.EmptyLength {
		return
	}

	if _, isLimited := flow.graph.analyzer.finiteNumber(site.Arguments()[settings.FirstElement]); isLimited {
		return
	}

	callee := skipOuter(site.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || !flow.endsInDepth(skipOuter(callee.Expression())) {
		flow.undecideOnce(site, false, flattening)
	}
}

// endsInDepth reports whether the type of a list, as it is before each assertion, shows that no
// list in it holds the outer one.
func (flow *programFlow) endsInDepth(list *shimast.Node) bool {
	current := flow.graph.analyzer.checker.GetTypeAtLocation(list)
	if !flow.isPlain(current) || !flow.isChecked(list) {
		return false
	}

	for seen := map[*shimchecker.Type]bool{}; !isPrimitiveType(current); {
		inner := flow.graph.analyzer.typeArguments(current)
		if seen[current] || len(inner) != singleMember {
			return false
		}

		seen[current] = true
		current = inner[settings.FirstElement]
	}

	return true
}
