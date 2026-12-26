package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
func (flow *valueFlow) readAgain() {
	for _, site := range flow.trees {
		var codes []*shimast.Node

		for _, run := range flow.graph.runs[flow.graph.runner(site)] {
			if run.site == site && !slices.Contains(codes, run.code) {
				codes = append(codes, run.code)
			}
		}

		for _, code := range codes {
			flow.readResult(site, code, codes)
		}
	}
}

// readResult adds the edges from one code to those of the codes of the same place
// that run on its result.
func (flow *valueFlow) readResult(site, code *shimast.Node, codes []*shimast.Node) {
	made, found := flow.functions[code]
	if !found {
		return
	}

	tree, inOrder := map[*entity]bool{}, []*entity(nil)
	add := func(cell *valueCell) {
		for _, held := range cell.inOrder {
			if !tree[held] {
				tree[held] = true
				inOrder = append(inOrder, held)
			}
		}
	}

	add(made.result)

	for index := 0; index < len(inOrder); index++ {
		flow.eachOwner(inOrder[index], map[*entity]bool{}, func(owner *entity) {
			add(owner.every)
			add(owner.getters)
		})
	}

	if !slices.ContainsFunc(inOrder, func(held *entity) bool { return flow.isMadeBy(code, held) }) {
		return
	}

	for _, next := range codes {
		runs, found := flow.functions[next]
		if found && (tree[runs.held] || flow.isCallbackAt(site, runs.held)) {
			flow.graph.add(codeRun{from: code, code: next, site: site, direct: false})
		}
	}
}

// eachOwner tells watch of an entity, and of every entity whose members it has
// too, as they are known now.
func (flow *valueFlow) eachOwner(held *entity, seen map[*entity]bool, watch func(owner *entity)) {
	if seen[held] {
		return
	}

	seen[held] = true

	watch(held)

	for _, parent := range slices.Concat(held.parents.inOrder, held.copies.inOrder) {
		flow.eachOwner(parent, seen, watch)
	}
}

// isMadeBy reports whether a code, or a code that it runs, can make an object.
func (flow *valueFlow) isMadeBy(code *shimast.Node, held *entity) bool {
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
func (flow *valueFlow) isCallbackAt(site *shimast.Node, function *entity) bool {
	runs, found := flow.callbacks[site]

	return found && runs.entered[function]
}

// flatten refuses a call of flat whose depth is no number of the source, unless
// the type of the list shows how deep it is.
func (flow *valueFlow) flatten(site *shimast.Node) {
	if site.Kind != shimast.KindCallExpression || len(site.Arguments()) == settings.EmptyLength ||
		skipOuter(site.Arguments()[settings.FirstElement]).Kind == shimast.KindNumericLiteral {
		return
	}

	callee := skipOuter(site.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		!flow.isPlain(flow.graph.analyzer.checker.GetTypeAtLocation(callee.Expression())) {
		flow.undecideOnce(site, false, flattening)
	}
}
