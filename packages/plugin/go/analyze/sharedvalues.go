package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file says whether two expressions can stand for the same object because of what
// the code of the program does. The types answer nothing here: an empty list is a value
// of every type of a list, and an assertion or any can lie. So the answer comes from the
// places that make the objects and from the ways that the values take through the
// program: an inclusion-based points-to analysis (programFlow), which reads no type.
//
// What code outside of the program gives has no place that makes it. Every way to such
// a value gets an object of its own instead (givenOrigin): the first parameter of a
// function, its field items, an element of this field. The program itself reaches one
// such object again only by the same way, by handing it on, by asking other code for it,
// or through a function of the library, and each of these is followed. Code outside of
// the program can put one object at two such ways: this is the part that the emitted
// code counts (sizeGuards), so the answer counts only where such a check stands.
//
// Something that is not known is the same object as everything else.

// givenOrigin is the way to a value that code outside of the program gives.
type givenOrigin struct {
	// root is what the way starts from: a parameter, a call or an object of the
	// program that other code can write to.
	root any
	// steps are the names of the members, from the root on.
	steps []string
	// isDeep says that the value can be the one at the end of these steps or any
	// value behind it.
	isDeep bool
	// isAnswer says that a call of other code gave the root: that code can hand out
	// every value that it got before.
	isAnswer bool
	// isReturned says that the value is one of those that the program handed to other
	// code before (givenValues.returned).
	isReturned bool
}

// isBack reports whether the value can be one that the program handed to other code.
func (origin *givenOrigin) isBack() bool { return origin.isAnswer || origin.isReturned }

// givenKey names the part of an entity that other code gives.
type givenKey struct {
	owner  *entity
	name   string
	isDeep bool
}

// handing is a call that hands values to other code.
type handing struct {
	site   *shimast.Node
	values *valueCell
}

// givenWrite is what the program writes to a member of a value from outside.
type givenWrite struct {
	owner  *entity
	values *valueCell
}

// givenValues is what makes a programFlow follow where the values from outside of the
// program come from. The recursion of functions does not ask this.
type givenValues struct {
	roots map[any]*entity
	parts map[givenKey]*entity
	// families are the values that start from one root, by their ways.
	families map[wayKey]*valueCell
	// members are the values from outside that have a member of a name, by their ways.
	members map[memberWay]*valueCell
	// expected are the cells of memberAt.
	expected map[givenKey]*valueCell
	// accessors are the cells of accessorsAt.
	accessors map[*entity]map[string]*valueCell
	// inherited are the parents and the copies of the values from outside.
	inherited *valueCell
	// inheritedContents is the cell of the function with this name, or nil before it is asked for.
	inheritedContents *valueCell
	// views are what a read of a member of such a value can give.
	views map[givenKey]*valueCell
	// contents are the cells of contentsOf.
	contents map[*entity]*valueCell
	// handed are the cells of handedBack.
	handed map[*valueCell]*valueCell
	// answers stands for every value that a call of other code gives: what is written to
	// one of them can be written to every value from outside.
	answers *entity
	// returned is what other code gives to a function that it got: everything that the
	// program has handed out.
	returned *entity
	// asked are the calls of hasAsked.
	asked map[outsideCall]bool
	// meetings remembers canShare, sets the numbers of the sets in it by their entities, and numbers
	// the same by the part of a cell.
	meetings map[setMeeting]bool
	sets     map[string]int
	numbers  map[partOfCell]int
	// kept is everything that the program has handed to other code.
	kept *valueCell
	// waiting is what to do when an object gets into kept.
	waiting map[*entity][]func()
	// collections are the methods of collections whose result is told apart.
	collections map[string]collectionMethod
	// pairs are the entries that entries gives at a place.
	pairs map[*shimast.Node]*entity
	// bound are the functions that bindUnfollowed makes at a call.
	bound map[*shimast.Node]*entity
	// unowned are the names under which outside itself can have got values that are not in handings or
	// writes. These are the calls, and the members of values from outside, through which kept got its values.
	unowned  map[string]bool
	handings []handing
	writes   []givenWrite
	// steps counts the inclusions, up to settings.GivenWorkLimit.
	steps int
}

// takesStep counts an inclusion, and reports whether it is followed.
func (given *givenValues) takesStep() bool {
	given.steps++

	return given.steps <= settings.GivenWorkLimit
}

// isLost reports whether the program has more ways for its values than are followed. Then
// every value can be each other one. The count depends on the program alone, so the same
// program gets the same answer on every computer.
func (flow *programFlow) isLost() bool {
	return flow.given != nil && flow.given.steps > settings.GivenWorkLimit
}

func (flow *programFlow) followGiven() {
	flow.given = &givenValues{
		roots:             map[any]*entity{},
		parts:             map[givenKey]*entity{},
		families:          map[wayKey]*valueCell{},
		members:           map[memberWay]*valueCell{},
		expected:          map[givenKey]*valueCell{},
		accessors:         map[*entity]map[string]*valueCell{},
		inherited:         newCell(),
		inheritedContents: nil,
		views:             map[givenKey]*valueCell{},
		meetings:          map[setMeeting]bool{},
		sets:              map[string]int{},
		numbers:           map[partOfCell]int{},
		asked:             map[outsideCall]bool{},
		contents:          map[*entity]*valueCell{},
		handed:            map[*valueCell]*valueCell{},
		answers:           newEntity(outsideEntity, nil),
		returned:          nil,
		kept:              newCell(),
		handings:          nil,
		writes:            nil,
		unowned:           map[string]bool{},
		waiting:           map[*entity][]func(){},
		collections:       collectionMethods(),
		pairs:             map[*shimast.Node]*entity{},
		bound:             map[*shimast.Node]*entity{},
		steps:             settings.EmptyLength,
	}
	flow.given.answers.origin = &givenOrigin{
		root: flow.given.answers, steps: nil, isDeep: true, isAnswer: true, isReturned: false,
	}
	flow.given.returned = flow.newGiven(
		&givenOrigin{root: flow.given.kept, steps: nil, isDeep: true, isAnswer: false, isReturned: true},
	)
	flow.move(flow.outside.every, flow.given.kept)
	flow.move(flow.outside.parents, flow.given.inherited)
	flow.move(flow.outside.copies, flow.given.inherited)
	flow.each(flow.given.kept, func(held *entity) {
		for _, act := range flow.given.waiting[held] {
			act()
		}

		delete(flow.given.waiting, held)
	})
}

// partOf is what other code gives as a member of an entity.
func (flow *programFlow) partOf(owner *entity, name string) *entity {
	return flow.givenPart(givenKey{owner: owner, name: name, isDeep: false})
}

// depthOf is what other code gives anywhere behind an entity, and the entity itself.
func (flow *programFlow) depthOf(owner *entity) *entity {
	return flow.givenPart(givenKey{owner: owner, name: "", isDeep: true})
}

func (flow *programFlow) givenPart(key givenKey) *entity {
	if flow.given == nil || key.owner.isWhole() || key.owner.origin != nil && key.owner.origin.isDeep {
		return key.owner
	}

	if part, found := flow.given.parts[key]; found {
		return part
	}

	part := flow.newGiven(key.origin())
	flow.given.parts[key] = part

	return part
}

// origin is the way to the part: the one to its owner, and one step more.
func (key givenKey) origin() *givenOrigin {
	origin := &givenOrigin{root: key.owner, steps: nil, isDeep: key.isDeep, isAnswer: false, isReturned: false}
	if known := key.owner.origin; known != nil {
		origin.root, origin.isAnswer = known.root, known.isAnswer
		origin.steps = slices.Clone(known.steps)
	}

	switch {
	case key.isDeep:
	case len(origin.steps) == settings.GivenStepLimit || key.goesRound(origin.steps):
		origin.isDeep = true
	default:
		origin.steps = append(origin.steps, key.name)
	}

	return origin
}

// contentsOf holds the members of an entity, also those that it has from other entities and
// those that other code gives. Every place that asks for them shares the cell.
func (flow *programFlow) contentsOf(held *entity) *valueCell {
	contents, found := flow.given.contents[held]
	if !found {
		contents = newCell()
		flow.given.contents[held] = contents

		if held.origin != nil {
			// Every value from outside has the same parents and copies.
			flow.move(flow.everyReadable(held), contents)
			flow.move(flow.inheritedContents(), contents)
		} else {
			flow.family(held, map[*entity]bool{}, func(owner *entity) {
				flow.move(flow.everyReadable(owner), contents)
			})
		}

		if held.kind != functionEntity {
			flow.depthGiven(held, contents)
		}
	}

	return contents
}

// inheritedContents holds the members that all values from outside have from other entities.
func (flow *programFlow) inheritedContents() *valueCell {
	if flow.given.inheritedContents == nil {
		contents := newCell()
		flow.given.inheritedContents = contents

		seen := map[*entity]bool{}

		flow.each(flow.given.inherited, func(relative *entity) {
			flow.family(relative, seen, func(owner *entity) { flow.move(flow.everyReadable(owner), contents) })
		})
	}

	return flow.given.inheritedContents
}

// depthGiven adds what other code gives behind an entity to a cell.
func (flow *programFlow) depthGiven(held *entity, into *valueCell) {
	if held.isGiven() || held.isWhole() {
		flow.put(into, flow.depthOf(held))
	} else {
		flow.whenKept(held, func() { flow.put(into, flow.depthOf(held)) })
		flow.putKept(held, anyMember, into)
	}
}

// goesRound reports whether a way takes a member a second time, as in node.next.next,
// names more members than are followed, or goes on behind the member of an object of the
// program. Then the value stands for everything behind it: otherwise a tree would have a
// value for each way through it.
func (key givenKey) goesRound(steps []string) bool {
	if len(steps) == settings.EmptyLength {
		return false
	}

	names := slices.DeleteFunc(slices.Clone(steps), func(step string) bool { return step == elementsName })

	return key.owner.isPartOfOwn() ||
		key.name != elementsName && (len(names) == settings.GivenNameLimit || slices.Contains(names, key.name))
}

// isPartOfOwn reports whether an entity is what other code can have written to an object
// of the program.
func (held *entity) isPartOfOwn() bool {
	if held.origin == nil {
		return false
	}

	_, isOwn := held.origin.root.(*entity)

	return isOwn && !held.origin.isBack()
}

// isWhole reports whether an entity stands for values of which nothing is known.
func (held *entity) isWhole() bool {
	switch held.kind {
	case unknownEntity, packageEntity, libraryEntity, resolverEntity:
		return true
	case outsideEntity:
		return held.origin == nil
	default:
		return false
	}
}

// newGiven is a value from outside. The answers of other code share their members, because
// each of them can be the same object.
func (flow *programFlow) newGiven(origin *givenOrigin) *entity {
	made := newEntity(outsideEntity, nil)

	if origin.isBack() {
		shared := *flow.given.answers
		made, made.alone = &shared, nil
		// It is an entity of its own in each set, also when the one that it copies stands in a set already.
		made.number = settings.EmptyLength
	}

	made.origin = origin
	made.getters, made.setters = flow.outside.getters, flow.outside.setters
	made.parents, made.copies = flow.outside.parents, flow.outside.copies

	for _, key := range origin.keysOf() {
		flow.put(flow.waysAt(key), made)
	}

	return made
}

// writtenOwner is the entity that keeps what is written to a member. A value that is not known
// can be each object that other code has got, so a write to it counts as one to an answer.
func (flow *programFlow) writtenOwner(owner *entity) *entity {
	if flow.given != nil && owner.kind == unknownEntity {
		return flow.given.answers
	}

	return owner
}

// noteWritten lets the answers of other code give everything that is written to a member
// of a value from outside.
func (flow *programFlow) noteWritten(owner *entity, name string, cell *valueCell) {
	if owner.origin != nil {
		for _, way := range owner.origin.keysOf() {
			flow.put(flow.membersAt(memberWay{way: way, name: name}), owner)
		}

		flow.move(cell, flow.cellOfMember(flow.outside, name))
		flow.given.writes = append(flow.given.writes, givenWrite{owner: owner, values: cell})
	}
}

// noteUnowned notes a name whose values something can put into outside itself, and not into a value from
// outside whose way is known.
func (flow *programFlow) noteUnowned(owner *entity, name string) {
	if flow.given != nil && owner == flow.outside {
		flow.given.unowned[name] = true
	}
}

// readable is the cell of a member of an entity as a read sees it. A value from outside
// has also what was written on another way that can lead to it, and what was written to an
// answer of other code. An answer has everything that was written to a value from outside.
// The program has handed all of this to other code, so returned stands for it: to pass each
// object on from every place where one arrives takes time and memory without a limit.
func (flow *programFlow) readable(owner *entity, name string) *valueCell {
	switch {
	case flow.isBack(owner):
		return flow.handedBack(flow.cellOfMember(flow.outside, name))
	case owner.origin == nil:
		return flow.shownMember(owner, name)
	default:
		return flow.viewOfMember(owner, name)
	}
}

// everyReadable is readable for a name that is not known.
func (flow *programFlow) everyReadable(owner *entity) *valueCell {
	switch {
	case flow.isBack(owner):
		return flow.handedBack(flow.outside.every)
	case flow.standsForMany(owner):
		return flow.grouped(owner.every)
	case owner.origin == nil:
		return owner.every
	default:
		return flow.viewOfAll(owner)
	}
}

// isBack reports whether an entity stands for values that other code can have got from the
// program before: an answer, whatever such code throws, or a value that is not known.
func (flow *programFlow) isBack(held *entity) bool {
	return flow.given != nil && (held == flow.outside || held.kind == unknownEntity ||
		held.origin != nil && held.origin.isBack())
}

// handedBack holds returned as soon as a cell of values that other code has holds one.
func (flow *programFlow) handedBack(written *valueCell) *valueCell {
	if view, found := flow.given.handed[written]; found {
		return view
	}

	view := newCell()
	flow.given.handed[written] = view
	flow.each(written, func(*entity) { flow.put(view, flow.given.returned) })

	return view
}

// writtenOutside is what an object of the program can hold under a name, or under every
// name, because something was written to an answer of other code: that can be the object.
func (flow *programFlow) writtenOutside(name string) *valueCell {
	switch {
	case flow.given == nil:
		return flow.shownMember(flow.outside, name)
	case name == anyMember:
		return flow.handedBack(flow.given.answers.every)
	default:
		return flow.handedBack(flow.member(flow.given.answers, name))
	}
}

// putKept adds what other code can have written to the member of an object of the program,
// and what the program wrote to it through an answer of other code.
func (flow *programFlow) putKept(held *entity, name string, into *valueCell) {
	flow.whenKept(held, func() {
		flow.put(into, flow.partOf(held, name))
		flow.move(flow.writtenOutside(name), into)
		flow.move(flow.handedBack(flow.member(flow.given.answers, anyMember)), into)
	})
}

// viewOfMember is what a read of a member of a value from outside gives.
func (flow *programFlow) viewOfMember(owner *entity, name string) *valueCell {
	return flow.viewOf(givenKey{owner: owner, name: name, isDeep: false}, flow.member(flow.given.answers, name),
		func(key wayKey) *valueCell { return flow.membersAt(memberWay{way: key, name: name}) },
		func(other *entity) *valueCell { return flow.member(other, name) })
}

// viewOfAll is viewOfMember for a name that is not known.
func (flow *programFlow) viewOfAll(owner *entity) *valueCell {
	return flow.viewOf(givenKey{owner: owner, name: "", isDeep: true}, flow.given.answers.every, flow.waysAt,
		func(other *entity) *valueCell { return other.every })
}

// viewOf joins what stands in the values that can be an owner. They are found under the ways that the
// one of the owner leads to.
func (flow *programFlow) viewOf(
	key givenKey, answered *valueCell, foundAt func(way wayKey) *valueCell, cellOf func(other *entity) *valueCell,
) *valueCell {
	if view, found := flow.given.views[key]; found {
		return view
	}

	view := newCell()
	flow.given.views[key] = view
	flow.move(flow.handedBack(answered), view)

	isFollowed := false

	// Most names stand in no value of the root, so the single ways are followed when the first one does.
	flow.each(foundAt(key.owner.origin.wayKey(nil, isAnyWay)), func(*entity) {
		if !isFollowed {
			isFollowed = true

			flow.followWays(key.owner.origin, view, foundAt, cellOf)
		}
	})

	return view
}

// followWays adds what stands in the values to which a way can lead to a view.
func (flow *programFlow) followWays(
	origin *givenOrigin, view *valueCell, foundAt func(way wayKey) *valueCell, cellOf func(other *entity) *valueCell,
) {
	for _, way := range origin.keysLedTo() {
		flow.each(foundAt(way), func(other *entity) {
			if origin.leadsTo(other.origin) {
				flow.move(cellOf(other), view)
			}
		})
	}
}

// memberAt is the cell of a member for a read of it. An entity gets a cell for the name only when something
// writes it: most reads ask for a name that the object does not have.
func (flow *programFlow) memberAt(owner *entity, name string) *valueCell {
	owner = flow.writtenOwner(owner)
	if cell, isWritten := owner.members[name]; isWritten {
		return cell
	}

	key := givenKey{owner: owner, name: name, isDeep: false}

	expected, found := flow.given.expected[key]
	if !found {
		expected = newCell()
		flow.given.expected[key] = expected
	}

	return expected
}

// noteMember gives the new cell of a member to the reads before it (memberAt).
func (flow *programFlow) noteMember(owner *entity, name string, cell *valueCell) {
	if flow.given == nil {
		return
	}

	if expected, found := flow.given.expected[givenKey{owner: owner, name: name, isDeep: false}]; found {
		flow.move(cell, expected)
	}
}

// accessorsAt holds the accessors that an entity has under a name, and those whose name is not known. An
// entity gets a cell for a name only when something defines an accessor there.
func (flow *programFlow) accessorsAt(held *entity, prefix, name string) *valueCell {
	held = flow.memberOwner(held)
	name = prefix + name

	accessors, found := flow.given.accessors[held][name]
	if found {
		return accessors
	}

	if flow.given.accessors[held] == nil {
		flow.given.accessors[held] = map[string]*valueCell{}
	}

	accessors = newCell()
	flow.given.accessors[held][name] = accessors

	for _, defined := range []string{name, prefix + anyMember} {
		if cell, isDefined := held.members[defined]; isDefined {
			flow.move(cell, accessors)
		}
	}

	return accessors
}

// memberOwner is the entity whose members an entity has: all answers of other code have those of one.
func (flow *programFlow) memberOwner(held *entity) *entity {
	held = flow.writtenOwner(held)
	if held.origin != nil && held.origin.isBack() {
		return flow.given.answers
	}

	return held
}

// noteAccessor gives the new cell of an accessor to the reads before it (accessorsAt).
func (flow *programFlow) noteAccessor(owner *entity, prefix, name string, cell *valueCell) {
	if flow.given == nil {
		return
	}

	asked := flow.given.accessors[flow.memberOwner(owner)]
	for _, read := range slices.Sorted(maps.Keys(asked)) {
		if read == name || name == prefix+anyMember && strings.HasPrefix(read, prefix) {
			flow.move(cell, asked[read])
		}
	}
}

// givenAt is the value that other code gives at a place: to a parameter, for example.
func (flow *programFlow) givenAt(place *shimast.Node) *entity { return flow.givenFrom(place, false) }

// answerAt is what a call of other code gives.
func (flow *programFlow) answerAt(place *shimast.Node) *entity { return flow.givenFrom(place, true) }

func (flow *programFlow) givenFrom(place *shimast.Node, isAnswer bool) *entity {
	if flow.given == nil {
		return flow.outside
	}

	if root, found := flow.given.roots[place]; found {
		return root
	}

	root := flow.newGiven(&givenOrigin{root: place, steps: nil, isDeep: false, isAnswer: isAnswer, isReturned: false})
	flow.given.roots[place] = root

	return root
}

// answer gives a call of other code its result: something of its own, or a value that
// the program handed to other code before.
func (flow *programFlow) answer(call *callFlow, target *entity) {
	if flow.given == nil || target.kind == unknownEntity {
		flow.put(call.result, target)

		return
	}

	flow.put(call.result, flow.answerAt(call.site))
}

// keep notes that other code gets a value of the program, with everything behind it. It
// can hand it back to every function that it gets.
func (flow *programFlow) keep(given *valueCell) {
	if flow.given != nil {
		flow.move(given, flow.given.kept)
	}
}

// giveBack are the arguments with which other code runs a function that it got.
func (flow *programFlow) giveBack() []*valueCell {
	if flow.given == nil {
		return []*valueCell{flow.only(flow.outside)}
	}

	return []*valueCell{flow.only(flow.given.returned)}
}

// writeAnywhere lets a function of the library that is not in the list of those that
// end write everything that it gets to a member of everything that it gets:
// Object.defineProperty does.
func (flow *programFlow) writeAnywhere(call *callFlow, contents *valueCell) {
	if flow.given == nil {
		return
	}

	for _, written := range call.arguments {
		flow.each(written, func(held *entity) { flow.writeEverywhere(call, held, contents) })
	}

	// Object itself, whose function it is, keeps nothing.
	flow.each(call.receiver, func(held *entity) {
		if flow.keepsArguments(held) {
			flow.writeEverywhere(call, held, contents)
		}
	})
}

// writeEverywhere writes to every member of an entity. A read gets an unknown value, which can
// be each object of the program, and other code counts as holding the contents. To pass each of
// them on to every such member takes time and memory without a limit.
func (flow *programFlow) writeEverywhere(call *callFlow, held *entity, contents *valueCell) {
	if held.kind != unknownEntity {
		flow.put(flow.member(held, anyMember), flow.unknown)
	}

	passing := *call
	passing.arguments = []*valueCell{contents}
	flow.giveAway(&passing)
}

// runsLibrary follows a function of the library that runs without a call in the source: a
// value of the type any has it as its toString, for example. Nothing is known of its
// result, and its object can keep what it gets.
func (flow *programFlow) runsLibrary(call *callFlow, target *entity) bool {
	if flow.given == nil || target.kind != libraryEntity {
		return false
	}

	flow.put(call.result, flow.unknown)
	flow.each(call.receiver, func(held *entity) {
		for _, argument := range call.arguments {
			flow.writeEverywhere(call, held, argument)
		}
	})

	return true
}

// writeUnnamed is writeAnywhere for a call such as open.push(list) on a value of the type
// any: the function can be one of the library, so it is no code outside of the program.
func (flow *programFlow) writeUnnamed(call *callFlow, callee *shimast.Node) {
	if flow.given != nil && flow.isUnnamed(callee) {
		flow.writeGiven(call)
	}
}

// writeUnknown is writeAnywhere for a function that is not known: Reflect.apply(open.push,
// open, [list]) runs one of the library too.
func (flow *programFlow) writeUnknown(call *callFlow, target *entity) {
	if flow.given == nil || target.kind != unknownEntity {
		return
	}

	if target != flow.unknown {
		flow.runBound(call, target)
	}

	if len(call.arguments) > settings.EmptyLength {
		flow.writeGiven(call)
	}
}

// bindUnfollowed is what bind gives for a function without a body in the project, such as
// groups.set.bind(groups). Its calls name neither the object nor the arguments that bind
// got, so it keeps them.
func (flow *programFlow) bindUnfollowed(call *callFlow) {
	if flow.given == nil {
		return
	}

	bound, found := flow.given.bound[call.site]
	if !found {
		bound = newEntity(unknownEntity, call.site)
		flow.given.bound[call.site] = bound
	}

	flow.put(call.result, bound)
	flow.move(call.receiver, bound.every)

	for _, argument := range call.arguments {
		flow.move(argument, bound.every)
	}
}

// runBound is a call of a function that bindUnfollowed made: it can write everything that
// it gets, and everything that bind got, to a member of each of these, and it can run the
// functions among them.
func (flow *programFlow) runBound(call *callFlow, bound *entity) {
	given, isNew := flow.result(call.site, bound.every, "bound")
	if !isNew {
		return
	}

	flow.move(bound.every, given)

	for _, argument := range call.arguments {
		flow.move(argument, given)
	}

	contents := newCell()
	flow.move(given, contents)
	flow.each(given, func(held *entity) {
		flow.membersOf(held, contents)

		if flow.keepsArguments(held) {
			flow.writeEverywhere(call, held, contents)
		}
	})

	flow.runCallbacks(call, contents, append([]*valueCell{bound.every}, call.arguments...))
}

// writeGiven writes the arguments of a call, their members and its object to each of them.
func (flow *programFlow) writeGiven(call *callFlow) {
	given, isNew := flow.result(call.site, call.receiver, "written")
	if !isNew {
		return
	}

	flow.move(call.receiver, given)

	for _, argument := range call.arguments {
		flow.move(argument, given)
		flow.each(argument, func(held *entity) { flow.membersOf(held, given) })
	}

	flow.writeAnywhere(call, given)
}

// isUnnamed reports whether a place names a member of a value of the type any, of which the
// type checker finds no declaration. A number names an element, and no member that the library
// declares.
func (flow *programFlow) isUnnamed(site *shimast.Node) bool {
	return isMemberAccess(site) && flow.accessedSymbol(site) == nil && !flow.graph.analyzer.namesElement(site)
}

// namesElement reports whether the key of an access is proven to be a number.
func (analyzer *Analyzer) namesElement(access *shimast.Node) bool {
	return access.Kind == shimast.KindElementAccessExpression &&
		analyzer.givesNumber(access.AsElementAccessExpression().ArgumentExpression)
}

// canBeMethod reports whether a read of a member that has no declaration can give a function
// of the library: a list behind the type any has push from its prototype.
func (flow *programFlow) canBeMethod(held *entity, use *memberUse) bool {
	if !flow.isUnnamed(use.site) {
		return false
	}

	_, isCollection := flow.given.collections[use.name]

	return callOf(use.site) != nil || !held.isLiteral() && (isCollection || !use.named)
}

// partGiven gives a read what other code can have written to the member of an object of
// the program that it got. A function that the program declares there stays what it is,
// and so does a member of the library.
func (flow *programFlow) partGiven(held *entity, use *memberUse) {
	if flow.given == nil || use.found != nil || use.platform || use.named && flow.declaresFunction(held, use.name) ||
		flow.readsFunction(use.site) {
		return
	}

	if flow.canBeMethod(held, use) {
		flow.put(use.into, flow.unknown)
	}

	flow.putKept(held, use.memberName(), use.into)
}

// whenKept runs an action when the program has handed an object of its own to other code,
// or as soon as it does.
func (flow *programFlow) whenKept(held *entity, act func()) {
	if flow.given.kept.has(held) {
		act()

		return
	}

	if flow.given.waiting[held] == nil {
		flow.given.waiting[held] = []func(){}
	}

	flow.given.waiting[held] = append(flow.given.waiting[held], act)
}

// declaresFunction reports whether a class or a literal declares a member as a function.
func (flow *programFlow) declaresFunction(held *entity, name string) bool {
	var members []*shimast.Node

	switch {
	case held.node == nil:
	case isClass(held.node):
		members = held.node.Members()
	case held.isLiteral():
		members = held.node.Properties()
	default:
	}

	return slices.ContainsFunc(members, func(member *shimast.Node) bool {
		if member.Name() == nil || !isFunctionMember(member) {
			return false
		}

		declared, known := flow.memberName(member.Name())

		return known && declared == name
	})
}

// isFunctionMember reports whether the declaration of a member gives it a function.
func isFunctionMember(member *shimast.Node) bool {
	if isCode(member) {
		return true
	}

	return (member.Kind == shimast.KindPropertyDeclaration || member.Kind == shimast.KindPropertyAssignment) &&
		member.Initializer() != nil && isFunctionExpression(skipOuter(member.Initializer()))
}

// memberName is the name that a use has, or anyMember.
func (use *memberUse) memberName() string {
	if use.named {
		return use.name
	}

	return anyMember
}

// readsFunction reports whether a place reads a member that the program declares as a
// function.
func (flow *programFlow) readsFunction(site *shimast.Node) bool {
	if site.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	symbol := flow.accessedSymbol(site)

	return symbol != nil && slices.ContainsFunc(symbol.Declarations(), isFunctionMember)
}

// meet reports whether two entities can stand for one object.
func (flow *programFlow) meet(one, other *entity) bool {
	switch {
	case one == other || one.kind == unknownEntity || other.kind == unknownEntity:
		return true
	case one.isGiven() && other.isGiven():
		return flow.meetGiven(one, other)
	default:
		return flow.comesBack(one, other) || flow.comesBack(other, one)
	}
}

// comesBack reports whether a value from outside can be an object that the program made and
// handed to other code.
func (flow *programFlow) comesBack(given, own *entity) bool {
	return given.isGiven() && (given.origin == nil || given.origin.isBack()) && flow.given.kept.has(own)
}

// meetGiven is meet for two values that the program does not make. What other code gives
// to a function that it got is one of the values that it had from the program.
func (flow *programFlow) meetGiven(one, other *entity) bool {
	switch {
	case one.isWhole() || other.isWhole():
		return true
	case one.origin.isReturned && !other.origin.isBack():
		return flow.isKeptGiven(other)
	case other.origin.isReturned && !one.origin.isBack():
		return flow.isKeptGiven(one)
	default:
		return one.origin.leadsTo(other.origin)
	}
}

// isKeptGiven reports whether the program handed a value from outside to other code again.
func (flow *programFlow) isKeptGiven(asked *entity) bool {
	return slices.ContainsFunc(flow.given.kept.inOrder, func(held *entity) bool {
		return held.isWhole() && !held.isLibraryFunction() ||
			held.origin != nil && !held.origin.isBack() && held.origin.leadsTo(asked.origin)
	})
}

// isLibraryFunction reports whether an entity is a function of the library, or what bind
// gives for a function without a body in the project. It is no list, a Set or a Map, so it is
// none that a caller gave.
func (held *entity) isLibraryFunction() bool {
	return held.kind == libraryEntity && shimast.IsFunctionLike(held.node) ||
		held.kind == unknownEntity && held.node != nil
}

// isGiven reports whether an entity stands for a value that the program does not make.
func (held *entity) isGiven() bool {
	return held.kind == outsideEntity || held.kind == packageEntity || held.kind == libraryEntity
}

// leadsTo reports whether two ways can lead to one value. From two roots they do so only
// when a call of other code gave one of them. From the same root the names decide: a
// member whose name is not known can be each one.
func (origin *givenOrigin) leadsTo(other *givenOrigin) bool {
	if origin.root != other.root {
		return origin.isBack() || other.isBack()
	}

	shorter, longer := origin, other
	if len(shorter.steps) > len(longer.steps) {
		shorter, longer = longer, shorter
	}

	isSame := slices.EqualFunc(shorter.steps, longer.steps[:len(shorter.steps)], func(step, next string) bool {
		return step == next || step == anyMember || next == anyMember
	})

	return isSame && (shorter.isDeep || len(shorter.steps) == len(longer.steps))
}

// meetsAny reports whether an entity can stand for an object that one of others stands
// for.
func (flow *programFlow) meetsAny(held *entity, others []*entity) bool {
	return slices.ContainsFunc(others, func(other *entity) bool { return flow.meet(held, other) })
}

// setMeeting is the question whether two sets of entities have two that meet. The answer can change when
// the program hands out more, so it holds for one size of what it has handed out.
type setMeeting struct {
	one, other, handed int
}

// canShare reports whether an object of one set can be one of the other set, once for the same two sets.
// The walks of a recursion ask it for every place that stores, and most of these have the same objects.
func (flow *programFlow) canShare(objects, others []*entity) bool {
	asked := setMeeting{
		one: flow.numberOfSet(objects), other: flow.numberOfSet(others), handed: len(flow.given.kept.inOrder),
	}

	answer, isKnown := flow.given.meetings[asked]
	if !isKnown {
		answer = slices.ContainsFunc(objects, func(held *entity) bool { return flow.meetsAny(held, others) })
		flow.given.meetings[asked] = answer
	}

	return answer
}

// partOfCell is the beginning of what a cell holds. A cell only gets more entities behind the others, so
// the same place and length always have the same ones.
type partOfCell struct {
	first  **entity
	length int
}

// numberOfSet gives the same number to the same entities, in whatever order they came. There is at
// least one.
func (flow *programFlow) numberOfSet(held []*entity) int {
	part := partOfCell{first: &held[settings.FirstElement], length: len(held)}

	number, isKnown := flow.given.numbers[part]
	if !isKnown {
		number = flow.newNumberOfSet(held)
		flow.given.numbers[part] = number
	}

	return number
}

// newNumberOfSet is numberOfSet for a part that nobody asked about.
func (flow *programFlow) newNumberOfSet(held []*entity) int {
	key := string(flow.keyOf(slices.SortedFunc(slices.Values(held), func(one, other *entity) int {
		return cmp.Compare(one.number, other.number)
	})))

	number, isKnown := flow.given.sets[key]
	if !isKnown {
		number = len(flow.given.sets)
		flow.given.sets[key] = number
	}

	return number
}

// givenFlow is the programFlow that follows where the values from outside come from. It
// is made when the first loop asks.
func (analyzer *Analyzer) givenFlow() *programFlow {
	if analyzer.sharing != nil {
		return analyzer.sharing
	}

	files := analyzer.followedFiles()
	flow := analyzer.newValueFlow(newEmptyGraph(analyzer), files)
	flow.followGiven()
	flow.follow(files)

	analyzer.sharing = flow

	return flow
}

// followedFiles are the files of the project in the order of their paths. The compiler
// gives them in the order of the imports, which says nothing about the program: no
// message may depend on it.
func (analyzer *Analyzer) followedFiles() []*shimast.SourceFile {
	var files []*shimast.SourceFile

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) && !file.IsDeclarationFile {
			files = append(files, file)
		}
	}

	slices.SortFunc(files, func(left, right *shimast.SourceFile) int {
		return cmp.Compare(left.FileName(), right.FileName())
	})

	return files
}

// objectsOf are the entities that an expression, or the object that a pattern takes apart,
// can stand for, or nil when that is not known.
func (analyzer *Analyzer) objectsOf(expression *shimast.Node) []*entity {
	flow := analyzer.givenFlow()

	cell := flow.patterns[expression]
	if expression.Kind != shimast.KindObjectBindingPattern {
		cell = flow.of(skipOuter(expression))
	}

	flow.spread()

	if flow.isLost() || cell == nil {
		return nil
	}

	return cell.inOrder
}

// canMeet reports whether the program can make two expressions stand for the same
// object. An expression without any entity can be everything.
func (analyzer *Analyzer) canMeet(one, other *shimast.Node) bool {
	first, second := analyzer.objectsOf(one), analyzer.objectsOf(other)
	if len(first) == settings.EmptyLength || len(second) == settings.EmptyLength {
		return true
	}

	return slices.ContainsFunc(first, func(held *entity) bool {
		return analyzer.givenFlow().meetsAny(held, second)
	})
}

// isParsed reports whether a value stands in the new tree that JSON.parse makes (parses).
func (origin *givenOrigin) isParsed() bool {
	root, isPlace := origin.root.(*shimast.Node)

	return isPlace && !origin.isAnswer && root.Kind == shimast.KindCallExpression
}

// namesOwnObjects reports whether an expression stands only for objects that the program
// makes or that a caller gives, and for none of the library or of a package.
func (analyzer *Analyzer) namesOwnObjects(expression *shimast.Node) bool {
	objects := analyzer.objectsOf(expression)

	return len(objects) > settings.EmptyLength && !slices.ContainsFunc(objects, (*entity).isWhole)
}

// takesOnlyData reports whether an expression stands only for objects that a literal of
// the program makes, and whether numbers, texts and booleans are all that is written to
// them under a calculated name. Such a write gives no list another operation.
func (analyzer *Analyzer) takesOnlyData(expression *shimast.Node) bool {
	objects := analyzer.objectsOf(expression)

	return len(objects) > settings.EmptyLength && !slices.ContainsFunc(objects, func(held *entity) bool {
		written, isWritten := held.members[anyMember]

		return !held.isLiteral() || isWritten && len(written.inOrder) > settings.EmptyLength
	})
}

// isLiteral reports whether an object literal makes an entity.
func (held *entity) isLiteral() bool {
	return held.kind == objectEntity && held.node.Kind == shimast.KindObjectLiteralExpression
}

// canGiveMembers reports whether code that gives the object of one expression a member
// can change what a member of another expression is: they can be one object, or the
// second one can inherit from the first one. An object of another program can be one of
// every class of the program, and nothing says from which objects it inherits.
func (analyzer *Analyzer) canGiveMembers(changed, read *shimast.Node) bool {
	targets, objects := analyzer.objectsOf(changed), analyzer.objectsOf(read)
	if len(targets) == settings.EmptyLength || len(objects) == settings.EmptyLength {
		return true
	}

	flow := analyzer.givenFlow()
	family := flow.familyOfAll(objects)
	isForeign := slices.ContainsFunc(family, (*entity).isGiven)

	return slices.ContainsFunc(targets, func(target *entity) bool {
		return target.isWhole() || isForeign && !target.isGiven() && !target.isLiteral() ||
			flow.meetsAny(target, family)
	})
}

// canBeOneOf reports whether an expression can stand for one of some objects of the
// program, or for one that inherits from them. What other code gives can be one of them
// only when other code can have it.
func (analyzer *Analyzer) canBeOneOf(targets []*entity, read *shimast.Node) bool {
	objects := analyzer.objectsOf(read)
	if len(targets) == settings.EmptyLength || len(objects) == settings.EmptyLength {
		return true
	}

	flow := analyzer.givenFlow()
	family := flow.familyOfAll(objects)
	isForeign := slices.ContainsFunc(family, (*entity).isGiven)

	return slices.ContainsFunc(targets, func(target *entity) bool {
		return target.isWhole() || isForeign && analyzer.canPublish(target) || flow.meetsAny(target, family)
	})
}

// familyOfAll are some objects with those from which they inherit.
func (flow *programFlow) familyOfAll(objects []*entity) []*entity {
	family := &valueTree{holds: map[*entity]bool{}, inOrder: nil}

	for _, object := range objects {
		flow.eachOwner(object, map[*entity]bool{}, func(owner *entity) { family.add(flow.only(owner)) })
	}

	return family.inOrder
}

// handedOver are the values that other code gets with a call: the arguments, and the
// object whose method it is.
func (flow *programFlow) handedOver(call *callFlow) []*valueCell {
	if flow.given == nil && !flow.takesThis(call.site) {
		return call.arguments
	}

	return append(slices.Clone(call.arguments), call.receiver)
}

// takesThis reports whether the function that a call runs states that it reads its this.
func (flow *programFlow) takesThis(site *shimast.Node) bool {
	if site.Kind != shimast.KindCallExpression {
		return false
	}

	signature := flow.graph.analyzer.checker.GetResolvedSignature(site)

	return signature != nil && signature.ThisParameter() != nil
}

// stepsThrough gives a call such as Iterator.from(lists).next() what the object of the call
// holds: the library can have made this iterator over lists of the program.
func (flow *programFlow) stepsThrough(call *callFlow) {
	step := flow.madeBy(call.site)
	flow.put(call.result, step)
	flow.eachOrGroup(call.receiver, func(held *entity) { flow.membersOf(held, flow.member(step, elementsName)) })
}

// attributes is what a component gets from the package that renders it. The flow does not
// follow which attribute of the element it is.
func (flow *programFlow) attributes() *entity {
	if flow.given == nil {
		return flow.outside
	}

	return flow.unknown
}

// parses gives the result of JSON.parse without a function that changes it. It is a new
// tree, in which every way leads to an object of its own
// (https://tc39.es/ecma262/multipage/structured-data.html#sec-json.parse).
func (flow *programFlow) parses(call *callFlow, name string) bool {
	if flow.given == nil || name != parsingFunction || call.spread || len(call.arguments) != singleArgument {
		return false
	}

	flow.put(call.result, flow.givenAt(call.site))

	return true
}

// parsingFunction makes a tree of a text.
const parsingFunction = jsonObject + memberSeparator + "parse"
