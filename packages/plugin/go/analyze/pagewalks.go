package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A recursion can go along the nodes of a page: from a node to its children, to its siblings or to its
// parents. The nodes are a finite tree at every moment: to put a node into itself or below itself is an
// error (https://dom.spec.whatwg.org/#concept-tree,
// https://dom.spec.whatwg.org/#concept-node-ensure-pre-insertion-validity). So a chain of calls ends when
// each of them goes on in one direction of the tree, and nothing puts nodes into the page before the
// chain has ended. Where code of the program can put nodes in, or where a call waits and other code
// runs between, the emitted code counts: a chain has no more calls than the tree had nodes at its start.

// pageDirection is an order of the nodes in which some members go on, and never back.
type pageDirection struct {
	members []string
	// start says from where the emitted code counts the nodes in this direction.
	start walkStart
}

// walkStart is the node whose tree has every node to which a walk can come.
type walkStart int

const (
	startsAtNode walkStart = iota
	startsAtParent
	startsAtRoot
)

// The members of a node that give nodes below it, and those above it.
const (
	collectionsBelow = "childNodes children getElementsByClassName getElementsByTagName getElementsByTagNameNS " +
		"querySelectorAll"
	nodesBelow = "firstChild firstElementChild lastChild lastElementChild querySelector"
	// hiddenNodes are roots of trees of their own, whose nodes stand behind their element
	// (https://dom.spec.whatwg.org/#concept-shadow-including-tree-order).
	hiddenNodes   = "content shadowRoot"
	nodesAbove    = "closest parentElement parentNode"
	hostAbove     = "host"
	nodesBehind   = "nextElementSibling nextSibling"
	nodesInFront  = "previousElementSibling previousSibling"
	closestMethod = "closest"
)

// pageDirections are the orders of a tree: down, in tree order, in tree order with the last child first,
// up, and the two orders in which the children come in front of their parent.
func pageDirections() []pageDirection {
	below := listedNames(collectionsBelow + settings.Space + nodesBelow + settings.Space + hiddenNodes)
	above := listedNames(nodesAbove + settings.Space + hostAbove)
	behind, inFront := listedNames(nodesBehind), listedNames(nodesInFront)

	return []pageDirection{
		{members: below, start: startsAtNode},
		{members: slices.Concat(below, behind), start: startsAtParent},
		{members: slices.Concat(below, inFront), start: startsAtParent},
		{members: slices.Concat(above, behind), start: startsAtRoot},
		{members: slices.Concat(above, inFront), start: startsAtRoot},
	}
}

// pageWalk is a part of the call graph that ends because it goes along the nodes of a page.
type pageWalk struct {
	// measured are the parameters with the nodes, by their functions.
	measured map[*shimast.Node]*shimast.Node
	runs     []graphRun
	arcs     []partArc
	start    walkStart
}

// walksPage proves that the calls of a part of the call graph end because they go along the nodes of a
// page, and notes the check that this needs.
func (found *structures) walksPage(part *recursivePart) bool {
	runs := found.pageRunsOf(part)

	// A walk that begins again at the top once, as heightsFall allows it, would need more steps
	// than the emitted code counts.
	arcs := neededArcs(part, found.pageArcs(runs), func(arcs []partArc) bool {
		return alwaysFalls(heightChanges(runs, arcs))
	})
	if arcs == nil || slices.ContainsFunc(arcs, func(arc partArc) bool { return found.holdsOwnObject(arc.from) }) {
		return false
	}

	members := membersOnWay(arcs)
	direction := directionOf(members)

	if direction == nil {
		return false
	}

	if !waitsBetween(part) && !found.growsPage(part, direction) {
		return true
	}

	walk := &pageWalk{runs: runs, arcs: arcs, measured: map[*shimast.Node]*shimast.Node{}, start: direction.start}
	if leavesTree(members) || !found.canCount(walk) {
		return false
	}

	found.pageWalks = append(found.pageWalks, walk)

	return true
}

// holdsOwnObject reports whether the program gives a parameter an object that it made itself and that is no
// node, behind an assertion: its members can lead back to it.
func (found *structures) holdsOwnObject(parameter *shimast.Node) bool {
	return slices.ContainsFunc(found.analyzer.objectsOf(parameter.Name()), func(held *entity) bool {
		if held.kind != objectEntity || held.node == nil || held.overrides || held.mixed {
			return false
		}

		return held.node.Kind == shimast.KindObjectLiteralExpression || isClass(held.node) ||
			held.node.Kind == shimast.KindArrayLiteralExpression && hasField(held)
	})
}

// hasField reports whether the program can have given a list a member beside its elements. Without one,
// nothing leads from the list to a node: the callback of map can get the whole list, and takes no step then.
func hasField(list *entity) bool {
	for name, cell := range list.members {
		if name != elementsName && name != lengthName && len(cell.inOrder) > settings.EmptyLength {
			return true
		}
	}

	return false
}

// membersOnWay are the members of the nodes along which some steps go.
func membersOnWay(arcs []partArc) []string {
	var members []string
	for _, arc := range arcs {
		members = withNames(members, arc.names...)
	}

	return members
}

// directionOf is the first direction in which all members go on, or nil.
func directionOf(members []string) *pageDirection {
	directions := pageDirections()

	index := slices.IndexFunc(directions, func(direction pageDirection) bool {
		return all(members, func(member string) bool { return slices.Contains(direction.members, member) })
	})
	if index < settings.FirstElement {
		return nil
	}

	return &directions[index]
}

// leavesTree reports whether a member leads into another tree, whose nodes the emitted code does not count.
func leavesTree(members []string) bool {
	return slices.ContainsFunc(listedNames(hiddenNodes+settings.Space+hostAbove), func(member string) bool {
		return slices.Contains(members, member)
	})
}

// waitsBetween reports whether other code can run between the calls of a part, or before they end.
func waitsBetween(part *recursivePart) bool {
	return slices.ContainsFunc(part.codes, leavesStack)
}

// pageRunsOf are the edges of a part without those that call a callback with itself: the graph adds
// them where it does not know what a method gives to its callback.
func (found *structures) pageRunsOf(part *recursivePart) []graphRun {
	return slices.DeleteFunc(found.runsOf(part), func(run graphRun) bool {
		other := graphRun{from: run.from, code: run.code, site: run.site, direct: false}

		return run.direct && found.callbackAt(run) != nil && found.analyzer.recursion.graph.has(other)
	})
}

// pageArcs are the steps from node to node that the calls make.
func (found *structures) pageArcs(runs []graphRun) []partArc {
	var arcs []partArc

	for _, run := range runs {
		for _, parameter := range parametersOf(run.code) {
			if arc := found.pageArc(run, parameter); arc != nil {
				arcs = append(arcs, *arc)
			}
		}
	}

	return arcs
}

// pageArc is what a call gives to a parameter, when it comes from a node in a parameter of the code that
// makes the call.
func (found *structures) pageArc(run graphRun, parameter *shimast.Node) *partArc {
	if !isPlainParameter(parameter) {
		return nil
	}

	step := found.stepInto(run, slices.Index(parametersOf(run.code), parameter))
	if step == nil || step.root == nil {
		return nil
	}

	isLower := step.isLower && (!step.canBeMissing || !found.canHoldNothing(step.root))

	return &partArc{run: run, from: step.root, into: parameter, names: step.members, isLower: isLower}
}

// stepInto is the step to the value that a call gives to the parameter at a position.
func (found *structures) stepInto(run graphRun, position int) *nodeStep {
	search := &pageStep{found: found, from: run.from, followed: nil}

	if !run.direct {
		given := found.callbackAt(run)
		if given == nil || given.position != position {
			return nil
		}

		return search.list(given.list)
	}

	argument := found.directArgument(run, position)
	if argument.value == nil {
		return nil
	}

	return search.node(argument.value)
}

// isPlainParameter reports whether a parameter has a name and gets its value only from the call.
func isPlainParameter(parameter *shimast.Node) bool {
	return !isPatternOrRest(parameter) && parameter.Initializer() == nil
}

// canHoldNothing reports whether a parameter can hold undefined or null: a step from there comes to
// nothing again.
func (found *structures) canHoldNothing(parameter *shimast.Node) bool {
	return !found.analyzer.holdsNode(parameter.Name()) || found.analyzer.trustOf(parameter.Name()).absent ||
		slices.ContainsFunc(
			found.analyzer.unionParts(found.analyzer.checker.GetTypeAtLocation(parameter.Name())), isPrimitiveType)
}

// callbackAt is the call of a method that gives the elements of a list, or of a collection of the page, to
// the code of an edge, or nil.
func (found *structures) callbackAt(run graphRun) *callbackCall {
	given := found.pageCallback(run.site)
	if given == nil || !isCode(run.code) || found.functionGiven(given.callback) != run.code {
		return nil
	}

	return given
}

// pageCallback is callbackCall for the lists and the collections of a page.
func (found *structures) pageCallback(call *shimast.Node) *callbackCall {
	if given := found.callbackCall(call); given != nil {
		return given
	}

	if call == nil || call.Kind != shimast.KindCallExpression || slices.ContainsFunc(call.Arguments(), isSpread) {
		return nil
	}

	list := found.listOfPageCall(call)
	if list == nil {
		return nil
	}

	return &callbackCall{
		list: list, callback: call.Arguments()[len(call.Arguments())-singleArgument], position: settings.FirstArgument,
	}
}

// listOfPageCall is the list whose elements Array.from(list, function) or list.forEach(function) gives to
// its last argument, or nil.
func (found *structures) listOfPageCall(call *shimast.Node) *shimast.Node {
	callee, arguments := skipOuter(call.Expression()), call.Arguments()
	name := accessedName(callee)

	switch {
	case name == nil:
		return nil
	case name.Text() == fromMethod && len(arguments) == elementAndIndex &&
		found.isLibraryObject(callee.Expression(), arrayTypeName):
		return arguments[settings.FirstArgument]
	case name.Text() == forEachMethod && len(arguments) == singleArgument &&
		found.analyzer.belongsToPage(callee.Expression()):
		return callee.Expression()
	default:
		return nil
	}
}
