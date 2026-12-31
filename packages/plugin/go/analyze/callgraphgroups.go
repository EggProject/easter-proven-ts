package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Some values of the graph stand for many objects at once: a value from outside, an object
// of the library or of a package, and what a throw statement throws. Everything that the
// project writes to one of them can be read at every place that reads one. When each of
// these places got a copy of the whole set, the work grew with the third power of the
// number of the files. A variable that is written at many places is such a value too: each
// place that reads it held everything that was written to it.
//
// So the set stands once, in the cell where it grows, and the places share one entity for
// it, a group. This is the implicit representation of
// https://arxiv.org/abs/2512.07299 for memory that code outside of the program reaches. A
// group changes no answer: each looks into it, and what every place would do in the same
// way with each entity of it is done once.
//
// Only the search for calls has groups. The one for shared objects (givenValues) has a value
// of its own for what comes back from other code.

// groupFilter says which entities of a cell a group leaves out, because the type of the
// place that reads them excludes them (exclusionsOf).
type groupFilter struct {
	outside, library, packages, functions, classes, methods bool
}

// drops reports whether the filter leaves an entity out.
func (filter groupFilter) drops(held *entity) bool {
	return filter.library && held.mixed || filter.methods && held.isMethod() || filter.dropsKind(held.kind)
}

func (filter groupFilter) dropsKind(kind entityKind) bool {
	switch kind {
	case outsideEntity:
		return filter.outside
	case libraryEntity:
		return filter.library
	case packageEntity:
		return filter.packages
	case functionEntity:
		return filter.functions
	case classEntity:
		return filter.classes
	default:
		return false
	}
}

// keepsEverything is the filter that keeps every entity.
func keepsEverything() groupFilter {
	return groupFilter{
		outside: false, library: false, packages: false, functions: false, classes: false, methods: false,
	}
}

// with is the filter that leaves out what one of two filters leaves out.
func (filter groupFilter) with(other groupFilter) groupFilter {
	return groupFilter{
		outside:  filter.outside || other.outside,
		library:  filter.library || other.library,
		packages: filter.packages || other.packages, functions: filter.functions || other.functions,
		classes: filter.classes || other.classes, methods: filter.methods || other.methods,
	}
}

// groupKey names a group: the cell whose entities it stands for, without some of them.
type groupKey struct {
	cell   *valueCell
	filter groupFilter
}

// valueGroups are the groups of a programFlow, and what is done once for each of them.
type valueGroups struct {
	made map[groupKey]*entity
	// wholes are the cells out of which the groups of without take their entities.
	wholes map[*entity]*valueCell
	// shown are the cells that hold a group instead of the entities of a cell.
	shown map[*valueCell]*valueCell
	// plain are the cells with the entities of a cell and of the groups in it.
	plain map[*valueCell]*valueCell
	// families are the members of an entity, and accessors its getters, also those that it
	// has from other entities.
	families map[*entity]*valueCell
	// copied are the entities that an entity copies, directly or through others.
	copied    map[*entity]*valueCell
	accessors map[*entity]*valueCell
	// outside holds, for a group, the values from outside in it.
	outside map[*entity]*valueCell
	// beside holds the elements of an entity without the entity itself (elementsBeside).
	beside map[*entity]*valueCell
	// closed holds, for a group, everything that its entities hold at any depth, lists the
	// same for the elements of the lists in it alone.
	closed map[*entity]*entity
	lists  map[*entity]*entity
	// contents and elements are the members and the elements of the entities of a group.
	contents map[*entity]*valueCell
	elements map[*entity]*valueCell
	views    map[viewName]*hiddenMember
	// settled are the groups of the sets that cells hold.
	settled map[string]*entity
	// numbered are the entities in them, by their numbers.
	numbered map[int]*entity
	members  map[hiddenName]*groupMember
	getters  map[*entity]*sharedCalls
	handed   map[*entity]*sharedCalls
	// settling are the cells that wait for a group in settled.
	settling []*valueCell
}

func newValueGroups() *valueGroups {
	return &valueGroups{
		made: map[groupKey]*entity{}, wholes: map[*entity]*valueCell{}, shown: map[*valueCell]*valueCell{},
		plain: map[*valueCell]*valueCell{}, families: map[*entity]*valueCell{},
		copied: map[*entity]*valueCell{}, accessors: map[*entity]*valueCell{},
		outside: map[*entity]*valueCell{}, beside: map[*entity]*valueCell{},
		closed: map[*entity]*entity{}, lists: map[*entity]*entity{}, contents: map[*entity]*valueCell{},
		settled: map[string]*entity{}, numbered: map[int]*entity{}, settling: nil,
		elements: map[*entity]*valueCell{}, views: map[viewName]*hiddenMember{},
		members: map[hiddenName]*groupMember{}, getters: map[*entity]*sharedCalls{},
		handed: map[*entity]*sharedCalls{},
	}
}

// groupOf is the entity that stands for everything that a cell holds.
func (flow *programFlow) groupOf(cell *valueCell) *entity {
	key := groupKey{cell: cell, filter: keepsEverything()}
	if group, found := flow.groups.made[key]; found {
		return group
	}

	group := newGroup(key)
	flow.groups.made[key] = group

	return group
}

// newGroup is an entity for a group, which has no members of its own and so none of the cells for them.
func newGroup(held groupKey) *entity {
	return &entity{
		node: nil, members: nil, every: nil, getters: nil, setters: nil, parents: nil, uncovered: nil,
		copies: nil, declared: nil, settles: nil, alone: nil, origin: nil, kind: groupEntity, held: held,
		number: settings.EmptyLength, isSettled: false, overrides: false, runsTogether: false, bound: false,
		mixed: false, named: false,
	}
}

// without is a group that leaves out some of the entities of another one, also of the
// groups in it. The order in which filters were added makes no other group: when each order
// had a group of its own, groups that hold each other were made again for every order.
func (flow *programFlow) without(group *entity, filter groupFilter) *entity {
	whole, isFiltered := flow.groups.wholes[group]
	if !isFiltered {
		whole = group.held.cell
	}

	key := groupKey{cell: whole, filter: group.held.filter.with(filter)}
	if key.filter == group.held.filter {
		return group
	}

	if made, found := flow.groups.made[key]; found {
		return made
	}

	made := newGroup(groupKey{cell: newCell(), filter: key.filter})
	flow.groups.made[key], flow.groups.wholes[made] = made, whole
	flow.moveFiltered(whole, made.held.cell, key.filter)

	return made
}

// moveFiltered is move for the entities that a filter keeps.
func (flow *programFlow) moveFiltered(from, into *valueCell, filter groupFilter) {
	flow.eachOrGroup(from, func(held *entity) {
		if held.kind == groupEntity {
			flow.put(into, flow.without(held, filter))
		} else if !filter.drops(held) {
			flow.put(into, held)
		}
	})
}

// grouped is what a place that reads a cell gets: the only entity in it, or the group of the
// cell as soon as it holds more.
func (flow *programFlow) grouped(cell *valueCell) *valueCell {
	if flow.given != nil {
		return cell
	}

	if shown, found := flow.groups.shown[cell]; found {
		return shown
	}

	shown := newCell()
	flow.groups.shown[cell] = shown
	flow.eachOrGroup(cell, func(held *entity) {
		if held == cell.inOrder[settings.FirstElement] {
			flow.put(shown, held)
		} else {
			flow.put(shown, flow.groupOf(cell))
		}
	})

	return shown
}

// standsForMany reports whether one entity stands for every value that comes from outside
// of the project, or for an object that every file can name.
func (flow *programFlow) standsForMany(held *entity) bool {
	switch held.kind {
	case outsideEntity, unknownEntity, libraryEntity, packageEntity:
		return flow.given == nil
	default:
		return false
	}
}

// shownMember is the cell of a member as a read sees it.
func (flow *programFlow) shownMember(owner *entity, name string) *valueCell {
	if flow.standsForMany(owner) {
		return flow.grouped(flow.member(owner, name))
	}

	if flow.given != nil && owner != flow.outside {
		return flow.memberAt(owner, name)
	}

	return flow.member(owner, name)
}

// familyOf holds the members of an entity, also those that it has from other entities. What
// these have is included from their own cells, so a chain of copies is walked once for the
// whole program and not once for each reader.
func (flow *programFlow) familyOf(held *entity) *valueCell {
	members, found := flow.groups.families[held]
	if !found {
		members = newCell()
		flow.groups.families[held] = members
		flow.move(held.every, members)
		flow.eachRelative(held, func(relative *entity) { flow.membersOf(relative, members) })
	}

	if flow.standsForMany(held) {
		return flow.grouped(members)
	}

	return members
}

// eachRelative tells watch of the entities whose members an entity has too.
func (flow *programFlow) eachRelative(held *entity, watch func(relative *entity)) {
	flow.eachSettled(held.parents, watch)
	flow.eachSettled(held.copies, watch)
}

// accessorsOf holds the getters of an entity, or of the entities of a group, also those that
// they have from others.
func (flow *programFlow) accessorsOf(held *entity) *valueCell {
	accessors, found := flow.groups.accessors[held]
	if found {
		return accessors
	}

	accessors = newCell()
	flow.groups.accessors[held] = accessors

	if held.kind == groupEntity {
		flow.eachSettled(held.held.cell, func(inner *entity) { flow.move(flow.accessorsOf(inner), accessors) })
	} else {
		flow.move(held.getters, accessors)
		flow.eachRelative(held, func(relative *entity) { flow.move(flow.accessorsOf(relative), accessors) })
	}

	return accessors
}

// eachOutside tells watch of the values from outside that a cell holds, also in a group. Every read of a
// member asks for them, and most of the entities that it looks at are objects of the program.
func (flow *programFlow) eachOutside(cell *valueCell, watch func(held *entity)) {
	flow.eachSettled(cell, func(held *entity) {
		switch held.kind {
		case groupEntity:
			flow.each(flow.outsideIn(held), watch)
		case outsideEntity:
			watch(held)
		default:
		}
	})
}

// outsideIn holds the values from outside in a group.
func (flow *programFlow) outsideIn(group *entity) *valueCell {
	outside, found := flow.groups.outside[group]
	if !found {
		outside = newCell()
		flow.groups.outside[group] = outside
		flow.eachSettled(group.held.cell, func(held *entity) {
			switch held.kind {
			case groupEntity:
				flow.move(flow.outsideIn(held), outside)
			case outsideEntity:
				flow.put(outside, held)
			default:
			}
		})
	}

	return outside
}

// closedGroup stands for the entities of a group and everything that these hold, at any
// depth: the members of its entities are in it too.
func (flow *programFlow) closedGroup(group *entity) *entity {
	if closed, found := flow.groups.closed[group]; found {
		return closed
	}

	reached := newCell()
	closed := flow.groupOf(reached)
	flow.groups.closed[group], flow.groups.closed[closed] = closed, closed
	flow.move(group.held.cell, reached)
	flow.each(reached, func(held *entity) {
		flow.membersOf(held, reached)

		// Code that gets a function can call it, and code that gets a class can construct it.
		switch held.kind {
		case functionEntity:
			flow.takeResult(flow.newGiving(held.node, reached), held)
		case classEntity:
			flow.put(reached, flow.class(held.node).instance)
		default:
		}
	})

	return closed
}

// listGroup stands for the entities of a group and the elements of the lists in it, at any
// depth: a list converts its elements.
func (flow *programFlow) listGroup(group *entity) *entity {
	if lists, found := flow.groups.lists[group]; found {
		return lists
	}

	reached := newCell()
	lists := flow.groupOf(reached)
	flow.groups.lists[group], flow.groups.lists[lists] = lists, lists

	// A group in it has the elements of its own lists already, so nobody walks them again here.
	add := func(held *entity) {
		if held.kind == groupEntity {
			held = flow.listGroup(held)
		}

		if held != lists {
			flow.put(reached, held)
		}
	}
	flow.eachSettled(group.held.cell, add)
	flow.eachOrGroup(reached, func(held *entity) {
		if flow.convertsElements(held) {
			flow.eachSettled(flow.member(held, elementsName), add)
		}
	})

	return lists
}

// groupContents holds the members of the entities of a group.
func (flow *programFlow) groupContents(group *entity) *valueCell {
	contents, found := flow.groups.contents[group]
	if !found {
		contents = newCell()
		flow.groups.contents[group] = contents
		flow.eachSettled(group.held.cell, func(held *entity) { flow.membersOf(held, contents) })
	}

	return contents
}

// groupElements holds the elements of the entities of a group.
func (flow *programFlow) groupElements(group *entity) *valueCell {
	elements, found := flow.groups.elements[group]
	if !found {
		elements = newCell()
		flow.groups.elements[group] = elements
		flow.eachSettled(group.held.cell, func(held *entity) { flow.elementsOf(held, elements) })
	}

	return elements
}

// viewName is a member that places read of a group.
type viewName struct {
	hiddenName

	place readingPlace
}

// groupView is what a read of a member finds in the entities of a group: the values, the
// getters, and the entities for which the place decides.
//
// A read of a method of the library finds other values than a read of a member that only has its name: an
// object that the library made gives its elements for the second one (readsMethod).
func (flow *programFlow) groupView(group *entity, use *memberUse) *hiddenMember {
	isMethod := flow.isMethodOfLibrary(use)

	place := readingPlace{accessed: "", isPrimitive: false, isHidden: false}
	if group.isSettled {
		place = flow.readingPlaceOf(use)
	}

	key := viewName{hiddenName: hiddenName{owner: group, name: use.name}, place: place}
	if isMethod {
		key.name = methodPrefix + use.name
	}

	if view, found := flow.groups.views[key]; found {
		return view
	}

	view := &hiddenMember{values: newCell(), getters: newCell(), whole: newCell()}
	flow.groups.views[key] = view

	inner := flow.newUse(nil, group.held.cell, view.values)
	inner.name, inner.named, inner.found = use.name, true, view
	inner.platform, inner.method, inner.place, inner.hidden = isMethod, isMethod, place, place.isHidden

	flow.eachSettled(group.held.cell, func(held *entity) { flow.read(held, inner) })

	return view
}

// readGroup gives the member of the entities of a group to a use.
func (flow *programFlow) readGroup(group *entity, use *memberUse) {
	if !use.named || use.name == ancestorMember {
		flow.each(group.held.cell, func(held *entity) { flow.read(held, use) })

		return
	}

	view := flow.groupView(group, use)
	flow.move(view.values, use.into)
	flow.each(view.whole, func(held *entity) { flow.readWhole(held, use) })

	if use.found != nil {
		flow.move(view.getters, use.found.getters)
	} else {
		flow.each(view.getters, func(getter *entity) {
			flow.runHidden(use.site, getter, use.receivers, nil, use.into)
		})
	}
}

// sharedCalls are functions of the project that places run in the same way: with the same
// arguments, so their parameters get them once, and each place gets one edge.
type sharedCalls struct {
	runs *sharedRuns
	// functions are the codes, and result is what they give.
	functions *valueCell
	result    *valueCell
	// others are the values that are no function of the project, as the getter of a description
	// that comes from outside, and receivers what each of them gets as this.
	others, receivers *valueCell
	arguments         []*valueCell
}

func newSharedCalls(arguments []*valueCell) *sharedCalls {
	return &sharedCalls{
		runs: newSharedRuns(), arguments: arguments, functions: newCell(), result: newCell(),
		others: newCell(), receivers: newCell(),
	}
}

// share adds a function, which gets the receivers as its this.
func (flow *programFlow) share(calls *sharedCalls, function *entity, receivers *valueCell) {
	if function.kind != functionEntity {
		flow.put(calls.others, function)
		flow.move(receivers, calls.receivers)

		return
	}

	call := &callFlow{
		site: function.node, runner: function.node, receiver: receivers, result: calls.result,
		entered: nil, values: nil, arguments: calls.arguments, missing: nil,
		known: false, outside: false, unknown: false, runsGroup: false, spread: function.bound, direct: false,
		constructs: false,
	}

	calls.runs.add(function.node)
	flow.put(calls.functions, function)
	flow.pass(call, flow.function(function.node))
	flow.takeResult(call, function)
}

// shareClass adds the construction of a class.
func (flow *programFlow) shareClass(calls *sharedCalls, class *entity) {
	calls.runs.add(class.node)

	passing := flow.newCall(class.node, newCell(), flow.ignored)
	passing.arguments, passing.spread = calls.arguments, true
	flow.passToClass(passing, class)
}

// joinCalls adds the functions of shared calls, which run already, to those of others.
func (flow *programFlow) joinCalls(inner, outer *sharedCalls) {
	inner.runs.join(outer.runs)
	flow.move(inner.functions, outer.functions)
	flow.move(inner.result, outer.result)
	flow.move(inner.others, outer.others)
	flow.move(inner.receivers, outer.receivers)
}

// runShared lets a place run the functions of shared calls. Where a call starts a new turn,
// the function around it does not run itself, so that place has edges of its own.
func (flow *programFlow) runShared(site *shimast.Node, calls *sharedCalls) {
	flow.each(calls.others, func(other *entity) {
		flow.runHidden(site, other, calls.receivers, calls.arguments, calls.result)
	})

	if flow.startsNewTurn(site) {
		flow.each(calls.functions, func(function *entity) {
			flow.addRun(flow.runnerOf(site), site, function.node, false)
		})

		return
	}

	flow.graph.addShared(sharedRun{from: flow.runnerOf(site), site: site, runs: calls.runs, isCall: false})
}

// groupMember is a member of the entities of a group that the language or the library runs. Most often
// there is none, so it gets its cells with the first thing that is found (find).
type groupMember struct {
	methods, getters *sharedCalls
	// functions are the methods for the places that pass something.
	functions *valueCell
	// given is what code outside of the project gives as the member, and givers are the entities with it.
	// Such a function does the same for each of them, so a place runs it once for all.
	given, givers *valueCell
	// others are the entities whose member is something else that runs.
	others *valueCell
	// waiting is what the groups and the places around it do when there is one, and isFound says that
	// there is.
	waiting []func()
	isFound bool
}

func newGroupMember() *groupMember {
	return &groupMember{
		methods: nil, getters: nil, functions: nil, given: nil, givers: nil, others: nil, waiting: nil, isFound: false,
	}
}

// memberOfGroup finds such a member once for all places.
func (flow *programFlow) memberOfGroup(group *entity, name string) *groupMember {
	key := hiddenName{owner: group, name: name}
	if found, isKnown := flow.groups.members[key]; isKnown {
		return found
	}

	found := newGroupMember()
	flow.groups.members[key] = found

	flow.eachSettled(group.held.cell, func(held *entity) {
		switch held.kind {
		case outsideEntity, libraryEntity:
		case groupEntity:
			flow.joinFound(flow.memberOfGroup(held, name), found)
		default:
			flow.joinFound(flow.memberOfEntity(held, name), found)
		}
	})

	return found
}

// joinMembers adds what an inner group has under a name to the group around it. Each entity
// is looked at once for the innermost group, and not once for each cell that holds it.
func (flow *programFlow) joinMembers(inner, outer *groupMember) {
	find(outer)
	flow.joinCalls(inner.methods, outer.methods)
	flow.joinCalls(inner.getters, outer.getters)
	flow.move(inner.functions, outer.functions)
	flow.move(inner.given, outer.given)
	flow.put(outer.givers, flow.groupOf(inner.givers))
	flow.move(inner.others, outer.others)
}

// joinFound is joinMembers for an entity or a group, which most often has nothing under the name. The
// group around it waits for the first thing that it has. When each group watched the members of each of
// its entities itself, these watchers took most of the memory of the graph.
func (flow *programFlow) joinFound(inner, outer *groupMember) {
	inner.whenFound(func() { flow.joinMembers(inner, outer) })
}

// whenFound acts as soon as there is such a member.
func (found *groupMember) whenFound(act func()) {
	if found.isFound {
		act()
	} else {
		found.waiting = append(found.waiting, act)
	}
}

// memberOfEntity finds what one entity has under a name, once for all groups with it.
func (flow *programFlow) memberOfEntity(held *entity, name string) *groupMember {
	key := hiddenName{owner: held, name: name}
	if found, isKnown := flow.groups.members[key]; isKnown {
		return found
	}

	found := newGroupMember()
	flow.groups.members[key] = found
	owner, member := flow.only(held), flow.hiddenMember(held, name)
	useOther := func(*entity) {
		find(found)
		flow.put(found.others, held)
	}
	useGiven := func(given *entity) {
		find(found)
		flow.put(found.given, given)
		flow.move(owner, found.givers)
	}
	eachRunning := func(cell *valueCell, watchFunction, watchOutside func(value *entity)) {
		flow.each(cell, func(value *entity) {
			switch value.kind {
			case functionEntity:
				find(found)
				watchFunction(value)
			case outsideEntity:
				watchOutside(value)
			case objectEntity:
				// An object that is no function cannot be called: the call throws.
			default:
				useOther(value)
			}
		})
	}

	eachRunning(member.whole, useOther, useGiven)
	eachRunning(member.getters, func(getter *entity) {
		flow.share(found.getters, getter, owner)
		flow.takeResult(flow.newGiving(getter.node, member.values), getter)
	}, useOther)
	eachRunning(member.values, func(method *entity) {
		flow.put(found.functions, method)
		flow.move(owner, flow.function(method.node).this)
		flow.share(found.methods, method, owner)
	}, useGiven)

	return found
}

// find makes the cells of a member at the first thing that it is, and tells everything that waits for it.
func find(found *groupMember) {
	if found.isFound {
		return
	}

	found.isFound = true
	found.methods, found.getters = newSharedCalls(noArguments()), newSharedCalls(noArguments())
	found.functions, found.others = newCell(), newCell()
	found.given, found.givers = newCell(), newCell()

	waiting := found.waiting
	found.waiting = nil

	for _, act := range waiting {
		act()
	}
}

// newGiving is a call that gives its result to a cell, for a function that runs elsewhere.
func (flow *programFlow) newGiving(site *shimast.Node, result *valueCell) *callFlow {
	return flow.newCall(site, newCell(), result)
}

// runGroupMember is runMember for the entities of a group.
func (flow *programFlow) runGroupMember(
	site *shimast.Node, group *entity, name string, arguments []*valueCell, result *valueCell,
) {
	found := flow.memberOfGroup(group, name)
	found.whenFound(func() { flow.runFoundMember(site, found, name, arguments, result) })
}

// runFoundMember is runGroupMember as soon as there is such a member.
func (flow *programFlow) runFoundMember(
	site *shimast.Node, found *groupMember, name string, arguments []*valueCell, result *valueCell,
) {
	flow.runShared(site, found.getters)
	flow.each(found.others, func(held *entity) { flow.runMemberOf(site, held, name, arguments, result) })
	flow.each(found.given, func(given *entity) { flow.runHidden(site, given, found.givers, arguments, result) })

	if len(arguments) == settings.EmptyLength {
		flow.runShared(site, found.methods)
		flow.move(found.methods.result, result)
	} else {
		flow.each(found.functions, func(method *entity) {
			flow.runHidden(site, method, newCell(), arguments, result)
		})
	}
}

// gettersOf are the getters of all entities of a group. Only a function is one.
func (flow *programFlow) gettersOf(group *entity) *sharedCalls {
	calls, found := flow.groups.getters[group]
	if found {
		return calls
	}

	calls = newSharedCalls(noArguments())
	flow.groups.getters[group] = calls
	flow.eachSettled(group.held.cell, func(held *entity) {
		if held.kind == groupEntity {
			flow.joinCalls(flow.gettersOf(held), calls)
		} else {
			flow.eachGetter(held, func(getter *entity) { flow.share(calls, getter, flow.only(held)) })
		}
	})

	return calls
}

// handOver runs every function of a group that code outside of the project gets.
func (flow *programFlow) handOver(site *shimast.Node, group *entity) {
	closed := flow.closedGroup(group)

	calls, found := flow.groups.handed[closed]
	if !found {
		calls = newSharedCalls(flow.giveBack())
		flow.groups.handed[closed] = calls
		flow.each(closed.held.cell, func(held *entity) {
			switch held.kind {
			case functionEntity:
				flow.share(calls, held, flow.only(flow.outside))
			case classEntity:
				flow.shareClass(calls, held)
			default:
			}
		})
	}

	flow.runShared(site, calls)
}
