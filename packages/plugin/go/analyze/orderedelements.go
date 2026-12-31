package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Several classes of own elements often have one base class, whose code puts into each element what a
// method of its class gives. The call graph has one connectedCallback for all of them, so an element
// that makes another one looks like a recursion. It has an end when no class makes elements of its own
// class again, also not through others: each reaction inside of another one belongs to a class that
// stands further back in this order.

// makesInOrder reports whether the classes of the elements that a part makes have such an order. Between
// two reactions the part has to stay in one element, so every code belongs to a class, and every other call
// names a method of this.
func (graph *callGraph) makesInOrder(part *recursivePart) bool {
	sites, isInside := graph.makersIn(part)
	if !isInside || len(sites) == settings.EmptyLength {
		return false
	}

	next := map[*shimast.Node][]*shimast.Node{}

	for _, class := range graph.defined {
		made, isKnown := graph.madeFor(class, sites)
		if !isKnown {
			return false
		}

		next[class] = made
	}

	return !slices.ContainsFunc(graph.defined, func(class *shimast.Node) bool { return leadsBack(class, next) })
}

// makersIn are the places of a part that make elements, and whether everything else in it stays in the
// element whose reaction runs.
func (graph *callGraph) makersIn(part *recursivePart) ([]*shimast.Node, bool) {
	var sites []*shimast.Node

	isInside := all(part.codes, func(code *shimast.Node) bool { return isClass(code) || isClass(code.Parent) })

	for _, run := range part.runs {
		if graph.makes[run.site] != nil && !graph.leaving[run.code] && classHoldingThis(run.site) != nil {
			sites = append(sites, run.site)
		} else {
			isInside = isInside && callsThis(run.site)
		}
	}

	return sites, isInside
}

// madeFor are the classes of the elements that some places make when this has a class.
func (graph *callGraph) madeFor(class *shimast.Node, sites []*shimast.Node) ([]*shimast.Node, bool) {
	var made []*shimast.Node

	lineage, areKnown := graph.analyzer.lineageOf(class), true

	for _, site := range sites {
		if !slices.Contains(lineage, classHoldingThis(site)) {
			continue
		}

		for _, search := range graph.makes[site] {
			classes, isKnown := search(class)
			made, areKnown = append(made, classes...), areKnown && isKnown
		}
	}

	return made, areKnown
}

// leadsBack reports whether steps lead from a class to itself.
func leadsBack(class *shimast.Node, next map[*shimast.Node][]*shimast.Node) bool {
	seen, open := map[*shimast.Node]bool{}, slices.Clone(next[class])

	for len(open) > settings.EmptyLength {
		current := open[settings.FirstElement]
		open = open[singleMember:]

		if current == class {
			return true
		}

		if !seen[current] {
			seen[current] = true
			open = append(open, next[current]...)
		}
	}

	return false
}

// classHoldingThis is the class that this belongs to at a place, or nil.
func classHoldingThis(site *shimast.Node) *shimast.Node {
	function := functionOfThis(site)
	if function != nil && !isClass(function) {
		function = function.Parent
	}

	if function == nil || !isClass(function) {
		return nil
	}

	return function
}

// callsThis reports whether a place calls a method of this, also the one of a base class.
func callsThis(site *shimast.Node) bool {
	if site.Kind != shimast.KindCallExpression || classHoldingThis(site) == nil {
		return false
	}

	callee := skipOuter(site.Expression())
	if isMemberAccess(callee) {
		callee = skipOuter(callee.Expression())
	}

	return callee.Kind == shimast.KindThisKeyword || callee.Kind == shimast.KindSuperKeyword
}

// lineageOf is a class with every class of the project that it extends.
func (analyzer *Analyzer) lineageOf(class *shimast.Node) []*shimast.Node {
	var lineage []*shimast.Node

	for class != nil && !slices.Contains(lineage, class) {
		lineage = append(lineage, class)

		base := extendedClass(class)
		if base == nil {
			break
		}

		class = analyzer.declaredClass(base)
	}

	return lineage
}

// methodOfClass is the method that an object of a class has under a name, or nil when it is not known.
func (analyzer *Analyzer) methodOfClass(class *shimast.Node, name string) *shimast.Node {
	for _, owner := range analyzer.lineageOf(class) {
		position := slices.IndexFunc(owner.Members(), func(member *shimast.Node) bool {
			return canHaveName(member, name)
		})
		if position < settings.FirstElement {
			continue
		}

		if member := codeOfOverload(owner.Members()[position]); analyzer.keepsCode(member) {
			return member
		}

		return nil
	}

	return nil
}

// canHaveName reports whether a member of the objects of a class has a name, or can have it.
func canHaveName(member *shimast.Node, name string) bool {
	return member.Name() != nil && !isStaticMember(member) &&
		(member.Name().Kind == shimast.KindComputedPropertyName || member.Name().Text() == name)
}
