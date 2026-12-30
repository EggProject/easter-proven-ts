package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// treeChange is what a place of the program can do with the trees of a page.
type treeChange int

const (
	// keepsTree is a place that at most takes nodes away.
	keepsTree treeChange = iota
	// putsText puts a text into an element, or cuts one in two: no node stands below a text.
	putsText
	// putsNodes puts nodes in.
	putsNodes
)

// growsPage reports whether code that the calls of a part run can put nodes there where the calls go.
func (found *structures) growsPage(part *recursivePart, direction *pageDirection) bool {
	graph := found.analyzer.recursion.graph
	changes := found.treeChanges()
	seen := map[*shimast.Node]bool{}

	largest := putsText
	if direction.start != startsAtNode {
		largest = keepsTree
	}

	for code := range reachedFrom(part.codes, func(code *shimast.Node) []*shimast.Node {
		return graph.newRuns(code, seen)
	}) {
		if changes[code] > largest {
			return true
		}
	}

	return false
}

// treeChanges says for each code the largest change that one of its places makes.
func (found *structures) treeChanges() map[*shimast.Node]treeChange {
	if found.changesOfTrees != nil {
		return found.changesOfTrees
	}

	found.changesOfTrees = map[*shimast.Node]treeChange{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if change := found.changeOfTree(node); change != keepsTree {
			code := found.analyzer.recursion.graph.runner(node)
			found.changesOfTrees[code] = max(found.changesOfTrees[code], change)
		}

		return node.ForEachChild(visit)
	}

	for _, file := range found.analyzer.followedFiles() {
		file.AsNode().ForEachChild(visit)
	}

	return found.changesOfTrees
}

// changeOfTree is what one place does.
func (found *structures) changeOfTree(node *shimast.Node) treeChange {
	largest := keepsTree

	if calls := found.analyzer.recursion.graph.calls[node]; calls != nil {
		for name := range calls.library {
			largest = max(largest, found.changeByFunction(node, listedName(name)))
		}
	}

	if isMemberAccess(node) && isWriteTarget(node) && found.analyzer.belongsToPlatform(node.Expression()) {
		largest = max(largest, found.analyzer.changeByWrite(node))
	}

	return largest
}

// changeByFunction is what a function of the library does. The functions that put nodes into a tree are
// those that run the reactions of own elements (reactingFunctions), and some that make elements which are
// never such ones.
func (found *structures) changeByFunction(call *shimast.Node, name string) treeChange {
	flow := found.analyzer.recursion.graph

	switch reactingFunctions()[name] {
	case putsArguments, replacesArguments, putsMarkup, replacesMarkup, reactsToAll:
		return putsNodes
	default:
	}

	switch {
	case name == "Text.splitText":
		return putsText
	case slices.Contains(listedNames("HTMLTableElement.createCaption HTMLTableElement.createTBody "+
		"HTMLTableElement.createTFoot HTMLTableElement.createTHead HTMLTableElement.insertRow "+
		"HTMLTableRowElement.insertCell HTMLTableSectionElement.insertRow"), name),
		flow.ending()[name].raises == insertsNodes:
		return putsNodes
	case slices.Contains(listedNames("ObjectConstructor.assign Reflect.set"), name):
		return found.changeByAssignment(call)
	default:
		return keepsTree
	}
}

// changeByAssignment is what a function does that writes members of its first argument.
func (found *structures) changeByAssignment(call *shimast.Node) treeChange {
	arguments := argumentsOf(call)
	if len(arguments) > settings.EmptyLength && arguments[settings.FirstArgument] != nil &&
		!found.analyzer.belongsToPlatform(arguments[settings.FirstArgument]) {
		return keepsTree
	}

	return putsNodes
}

// changeByWrite is what a write to a member of an object of the platform does.
func (analyzer *Analyzer) changeByWrite(target *shimast.Node) treeChange {
	name := accessedName(target)
	if name == nil {
		return putsNodes
	}

	switch {
	case slices.Contains(listedNames("data nodeValue text textContent"), name.Text()):
		return putsText
	case reactingFields()[name.Text()] != reactsNever, name.Text() == "title", analyzer.writesMarkup(target):
		return putsNodes
	default:
		return keepsTree
	}
}
