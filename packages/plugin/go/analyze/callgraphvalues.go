package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The members of an entity that have no name of their own.
const (
	// elementsName holds the elements of an array, a Map, a Set or a generator.
	elementsName = "[elements]"
	// anyMember holds what is written under a name that is not known: every
	// member read can give it.
	anyMember = "[any]"
	// getterPrefix and setterPrefix stand before the name of an accessor.
	getterPrefix = "get "
	setterPrefix = "set "
)

// entityKind says what a value of the program is for the call graph.
type entityKind int

const (
	// unknownEntity comes from syntax that the graph does not follow.
	unknownEntity entityKind = iota
	functionEntity
	classEntity
	// objectEntity is an instance of a class, a literal, or an object that the
	// library makes.
	objectEntity
	// outsideEntity is a value that code outside of the project hands in.
	outsideEntity
	// libraryEntity is a function or an object of ECMAScript or of the platform.
	libraryEntity
	// packageEntity is a value of a package, or a function without a body.
	packageEntity
	// resolverEntity is a function that settles a Promise: resolve, and the
	// callback that an await gives to then.
	resolverEntity
	// groupEntity stands for everything that a cell holds (valueGroups).
	groupEntity
)

// entity stands for all values that one place of the source makes.
type entity struct {
	// node is the function, the class, the literal or the call that makes it, and
	// the declaration of a function of the library.
	node *shimast.Node
	// members are the values that were written under each name.
	members map[string]*valueCell
	// every, getters and setters hold all members, for a name that is not known.
	every   *valueCell
	getters *valueCell
	setters *valueCell
	// parents are the entities whose members it has too, unless it declares its own.
	parents *valueCell
	// copies are the entities whose members were copied to it: { ...value }.
	copies   *valueCell
	declared map[string]bool
	// settles is what a resolverEntity fills.
	settles *valueCell
	// alone is the cell that holds only this entity, for every place that uses it.
	alone *valueCell
	// origin is the way on which code outside of the project gives the value, or nil.
	origin *givenOrigin
	// held is what a groupEntity stands for.
	held groupKey
	kind entityKind
	// overrides says that its class extends a class of the library.
	overrides bool
	// bound says that it is a function after bind, whose first arguments are fixed.
	bound bool
	// mixed says that the library made it: a read of any name can give its elements.
	// named says that these can also be members that the language runs, such as
	// toString.
	mixed bool
	named bool
}

// valueCell is a place that holds entities: an expression, a variable, a member,
// the result of a function.
type valueCell struct {
	holds    map[*entity]bool
	inOrder  []*entity
	watchers []*cellWatcher
	queued   bool
}

// cellWatcher is told once of every entity of a cell, in the order of arrival.
type cellWatcher struct {
	watch func(held *entity)
	// seen are the entities that it knows, once there is a group.
	seen map[*entity]bool
	told int
	// takesGroups says that watch handles a group as one entity. Every other watcher is
	// told of the entities in it.
	takesGroups bool
}

// cellMove is an inclusion: what one cell holds the other one holds too.
type cellMove struct {
	from, into *valueCell
}

func newCell() *valueCell {
	return &valueCell{holds: map[*entity]bool{}, inOrder: nil, watchers: nil, queued: false}
}

func newEntity(kind entityKind, node *shimast.Node) *entity {
	return &entity{
		node: node, members: map[string]*valueCell{}, every: newCell(), getters: newCell(), setters: newCell(),
		parents: newCell(), copies: newCell(), declared: map[string]bool{}, settles: nil, alone: nil, origin: nil,
		kind: kind, held: groupKey{cell: nil, filter: keepsEverything()},
		overrides: false, bound: false, mixed: false, named: false,
	}
}

// put adds an entity to a cell.
func (flow *programFlow) put(cell *valueCell, held *entity) {
	if cell == flow.ignored || cell.holds[held] {
		return
	}

	cell.holds[held] = true
	cell.inOrder = append(cell.inOrder, held)
	flow.queue(cell)
}

// each tells watch of every entity that the cell holds or will hold, also in a group.
func (flow *programFlow) each(cell *valueCell, watch func(held *entity)) {
	flow.watch(cell, &cellWatcher{watch: watch, told: settings.EmptyLength, takesGroups: false, seen: nil})
}

// eachOrGroup is each for a watch that handles a group as one entity.
func (flow *programFlow) eachOrGroup(cell *valueCell, watch func(held *entity)) {
	flow.watch(cell, &cellWatcher{watch: watch, told: settings.EmptyLength, takesGroups: true, seen: nil})
}

func (flow *programFlow) watch(cell *valueCell, watcher *cellWatcher) {
	if flow.given != nil && !flow.given.takesStep() {
		return
	}

	cell.watchers = append(cell.watchers, watcher)
	flow.queue(cell)
}

// tell tells a watcher of the next entity of its cell.
func (flow *programFlow) tell(watcher *cellWatcher, cell *valueCell) {
	held := cell.inOrder[watcher.told]
	watcher.told++

	if watcher.takesGroups || watcher.seen == nil && held.kind != groupEntity {
		watcher.watch(held)

		return
	}

	if watcher.seen == nil {
		watcher.seen = map[*entity]bool{}
		for _, known := range cell.inOrder[:watcher.told-singleMember] {
			watcher.seen[known] = true
		}
	}

	flow.tellGroup(watcher, held)
}

// tellGroup tells a watcher of an entity, or of everything in a group, unless it knows it.
func (flow *programFlow) tellGroup(watcher *cellWatcher, held *entity) {
	switch {
	case watcher.seen[held]:
	case held.kind == groupEntity:
		watcher.seen[held] = true
		flow.eachOrGroup(held.held.cell, func(inner *entity) { flow.tellGroup(watcher, inner) })
	default:
		watcher.seen[held] = true
		watcher.watch(held)
	}
}

// expanded are the entities that a cell holds now, also those in its groups.
func (cell *valueCell) expanded() []*entity {
	if !slices.ContainsFunc(cell.inOrder, func(held *entity) bool { return held.kind == groupEntity }) {
		return cell.inOrder
	}

	tree := &valueTree{holds: map[*entity]bool{}, inOrder: nil}
	tree.add(cell)

	return tree.inOrder
}

// queue notes that a cell has watchers that do not know all of its entities.
func (flow *programFlow) queue(cell *valueCell) {
	if !cell.queued {
		cell.queued = true
		flow.waiting = append(flow.waiting, cell)
	}
}

// move makes everything that from holds, now or later, a value of into.
func (flow *programFlow) move(from, into *valueCell) {
	step := cellMove{from: from, into: into}
	if from == into || into == flow.ignored || flow.moves[step] {
		return
	}

	flow.moves[step] = true
	flow.eachOrGroup(from, func(held *entity) { flow.put(into, held) })
}

// spread tells all watchers of all entities, until nothing is new.
func (flow *programFlow) spread() {
	for len(flow.waiting) > settings.EmptyLength && !flow.isLost() {
		cell := flow.waiting[settings.FirstElement]
		flow.waiting = flow.waiting[singleMember:]
		cell.queued = false

		// A watcher can add watchers and entities to the cell it watches.
		for index := settings.FirstElement; index < len(cell.watchers); index++ {
			watcher := cell.watchers[index]
			for watcher.told < len(cell.inOrder) {
				flow.tell(watcher, cell)
			}
		}
	}
}

// member is the cell of a named member of an entity.
func (flow *programFlow) member(owner *entity, name string) *valueCell {
	owner = flow.writtenOwner(owner)

	if cell, found := owner.members[name]; found {
		return cell
	}

	cell := newCell()
	owner.members[name] = cell

	switch {
	case strings.HasPrefix(name, getterPrefix):
		flow.move(cell, owner.getters)
	case strings.HasPrefix(name, setterPrefix):
		flow.move(cell, owner.setters)
	default:
		flow.move(cell, owner.every)
		flow.noteWritten(owner, name, cell)
	}

	return cell
}
