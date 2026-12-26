package analyze

import "iter"

// componentSearch finds the strongly connected components of a graph (Tarjan,
// Depth-First Search and Linear Graph Algorithms, 1972): the nodes that lead to
// one another. What a node leads to is the same for a whole component, so it is
// found once and not again for every node.
type componentSearch[Node comparable] struct {
	// next are the nodes that a node leads to.
	next func(node Node) iter.Seq[Node]
	// isFinished reports whether the component of a node was finished, and
	// finish gets each component when those that it leads to are finished.
	isFinished func(node Node) bool
	finish     func(component []Node)
	positions  map[Node]int
	open       []Node
}

func searchComponents[Node comparable](
	start Node, next func(node Node) iter.Seq[Node], isFinished func(node Node) bool, finish func(component []Node),
) {
	search := componentSearch[Node]{
		next: next, isFinished: isFinished, finish: finish, positions: map[Node]int{}, open: nil,
	}
	search.visit(start)
}

// visit returns the lowest position of an open node that a node leads to.
func (search *componentSearch[Node]) visit(node Node) int {
	position := len(search.open)
	search.positions[node] = position
	search.open = append(search.open, node)
	lowest := position

	for other := range search.next(node) {
		if search.isFinished(other) {
			continue
		}

		reached, isOpen := search.positions[other]
		if !isOpen {
			reached = search.visit(other)
		}

		lowest = min(lowest, reached)
	}

	if lowest == position {
		search.finish(search.open[position:])
		search.open = search.open[:position]
	}

	return lowest
}
