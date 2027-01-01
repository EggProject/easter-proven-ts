package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callbackRuns stand for all calls that the functions of the library make at one
// place: what their callbacks get, what they give back, and which ones run.
type callbackRuns struct {
	given, returned *valueCell
	entered         map[*entity]bool
}

// enterLibrary runs a function of ECMAScript or of the platform: its callbacks
// get what it gathers, and it can give back all of that. An object of the
// library, such as Math, is no function: the declaration of its member names the
// function that runs.
func (flow *programFlow) enterLibrary(call *callFlow, target *entity) {
	if !shimast.IsFunctionLike(target.node) {
		call.makeIterator(target.node)

		return
	}

	name := libraryName(target.node)
	flow.graph.callsAt(call.site).library[name] = true

	if flow.parses(call, name) {
		call.known = true

		return
	}

	owner, _, _ := strings.Cut(name, memberSeparator)
	if protocols()[owner] {
		call.known = true
		flow.put(call.result, flow.answerAt(call.site))
		flow.stepsThrough(call)

		return
	}

	run := flow.libraryRun(call, target, name)
	if name == assigningFunction {
		flow.mix(call)
	}

	flow.throwGiven(run)

	switch {
	case flow.given == nil && run.behaviour.maps:
		flow.runMapping(run)
	case run.behaviour.defines:
		flow.define(run)
	case !flow.runCollection(run):
		flow.runListed(run, owner)
	default:
	}
}

// makeIterator is a call of the constructor of the class Iterator, which makes an object and runs no
// code of the program
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-iterator-constructor).
// TypeScript does not declare it, so the variable stands for it.
func (call *callFlow) makeIterator(library *shimast.Node) {
	if call.constructs && library != nil && libraryName(library) == iteratorClass {
		call.known = true
	}
}

// runMapping follows map and flatMap of a list in the search for calls. The new list holds what
// the callback gives, and for flatMap the elements of the lists that it gives, but nothing that
// the callback gets (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.map).
func (flow *programFlow) runMapping(run *libraryRun) {
	call := run.call
	made := flow.madeBy(call.site)
	elements := flow.member(made, elementsName)
	runs := flow.callbacksGetting(call.site, elements, newCell())

	run.contents, run.read = runs.given, runs.given
	flow.gatherValues(run)
	flow.runCallbacks(call, elements, call.arguments)
	flow.runOwn(run)
	flow.move(flow.groupElements(flow.groupOf(runs.returned)), elements)
	flow.put(call.result, made)

	// ArraySpeciesCreate can make the new list with the class of the object of the call, or with
	// one that is not known.
	flow.each(call.receiver, func(held *entity) {
		if held.kind != objectEntity || isClass(held.node) {
			flow.put(call.result, held)
		}
	})
}

// runListed follows a function of the library by the way in which it behaves.
func (flow *programFlow) runListed(run *libraryRun, owner string) {
	call := run.call

	flow.makeResult(run)
	flow.giveCallbacks(run)
	flow.gatherValues(run)
	flow.storeEntries(run)
	flow.runGiven(run)
	flow.runOwn(run)
	flow.runEntries(run)
	flow.passLater(run)
	flow.missLater(run)
	flow.noteTrees(run)
	flow.raise(run)
	flow.react(run)
	flow.makeForPage(run)
	flow.observe(run)

	if listedName(run.name) == addingListener {
		flow.listen(call)
	}

	flow.writeUnlisted(run, owner)

	switch {
	case givesPrimitive(run.target) || run.name == elementConstructor:
	case flow.givesNewError(owner) || run.makesCollection() || run.isListed && run.behaviour.empty:
		flow.put(call.result, flow.madeBy(call.site))
	case flow.givesNodes(run):
		filter := keepsEverything()
		filter.functions, filter.classes = true, true
		flow.moveFiltered(run.contents, call.result, filter)
	default:
		flow.move(run.contents, call.result)
	}
}

// givesNodes reports whether a function of a page gives an object that is no function and no class, such
// as a node, by the type of its result.
func (flow *programFlow) givesNodes(run *libraryRun) bool {
	given := presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(run.call.site))

	return isOfPage(run.target) && len(given) > settings.EmptyLength && all(given, func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsObject != noFlags &&
			flow.countSignatures(member, shimchecker.SignatureKindCall) == settings.EmptyLength &&
			flow.countSignatures(member, shimchecker.SignatureKindConstruct) == settings.EmptyLength
	})
}

// runEntries runs the method with which a constructor of a collection adds each entry: a class
// that extends the collection can have its own
// (https://tc39.es/ecma262/multipage/keyed-collections.html#sec-map-iterable).
func (flow *programFlow) runEntries(run *libraryRun) {
	if adding := run.addingMethod(); adding != "" {
		entry := flow.entriesGiven(run.call, adding)
		flow.runMember(
			run.call.site, run.call.receiver, adding, []*valueCell{entry, entry}, flow.ignored,
		)
	}
}

// entriesGiven is what such a constructor gives its method: the elements of its argument, or for
// a Map what those hold, and nothing of the new object. Behind a spread the argument can be a
// list of arguments.
func (flow *programFlow) entriesGiven(call *callFlow, adding string) *valueCell {
	given := newCell()

	for _, argument := range call.arguments {
		elements := []*valueCell{flow.iterate(call.site, argument)}
		if call.spread {
			elements = append(elements, flow.iterate(call.site, elements[settings.FirstElement]))
		}

		for _, element := range elements {
			flow.move(element, given)
		}
	}

	if adding != setMethod {
		return given
	}

	parts := newCell()

	flow.eachOrGroup(given, func(held *entity) { flow.membersOf(held, parts) })

	return parts
}

// passLater gives the callback of a timer the arguments behind the time
// (https://html.spec.whatwg.org/multipage/timers-and-user-prompts.html#dom-settimeout).
func (flow *programFlow) passLater(run *libraryRun) {
	if run.behaviour.callbacks != defersCallbacks {
		return
	}

	passing := *run.call
	passing.spread, passing.receiver = true, newCell()

	for _, argument := range run.call.arguments {
		flow.each(argument, func(held *entity) {
			if held.kind == functionEntity {
				flow.pass(&passing, flow.function(held.node))
			}
		})
	}
}

// missLater notes the functions of a package that a timer, an event or a DisposableStack calls later:
// nothing shows that they end, and no place of the program calls them.
func (flow *programFlow) missLater(run *libraryRun) {
	if flow.given != nil || run.behaviour.callbacks != defersCallbacks && !run.behaviour.later {
		return
	}

	runs := &callbackRuns{given: newCell(), returned: newCell(), entered: map[*entity]bool{}}
	note := func(held *entity) {
		if held.kind == packageEntity {
			flow.runCallback(run.call.site, runs, held)
		}
	}

	for _, argument := range run.call.arguments {
		flow.each(argument, note)
	}
}

// givesNewError reports whether a call makes an error. It gives nothing but the new object,
// which holds what the call gathers, and never what a conversion of its text gives. For any
// other object the contents count as given too: await reads those of a Promise.
func (flow *programFlow) givesNewError(owner string) bool {
	return flow.given != nil && strings.HasSuffix(owner, errorConstructorName)
}

// writeUnlisted is what a function that is not in the list of those that end can write, and
// what it keeps when it is bind, as in groups.set["bind"](groups).
//
// A new Proxy keeps its target and its handler for itself, and gives them to nobody
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-proxycreate).
// The functions of the handler run where the program uses the Proxy, and can get every
// object that inherits from it.
func (flow *programFlow) writeUnlisted(run *libraryRun, owner string) {
	switch {
	case run.isListed:
	case flow.given != nil && run.name == proxyFunction:
		flow.put(flow.callbacksAt(run.call.site, run.contents).given, flow.unknown)
		flow.runCallbacks(run.call, run.contents, []*valueCell{run.contents})
	default:
		flow.writeAnywhere(run.call, run.contents)
	}

	if slices.Contains(functionOwners(), owner) {
		flow.bindUnfollowed(run.call)
	}
}

// libraryRun is a call that runs a function of the library.
type libraryRun struct {
	call *callFlow
	// target is the declaration of the function.
	target *shimast.Node
	// contents is what the call gives back, and read is what it converts and reads: the same
	// cell, unless the result holds less than the function reads.
	contents  *valueCell
	read      *valueCell
	name      string
	behaviour endingFunction
	// isListed says that the function is in the list of those that end.
	isListed bool
}

// addingMethod is the method with which a constructor of a collection adds each entry, or
// nothing for every other function.
func (run *libraryRun) addingMethod() string {
	owner, _, _ := strings.Cut(run.name, memberSeparator)
	collection, isConstructor := strings.CutSuffix(owner, constructorSuffix)

	switch {
	case !isConstructor || !run.call.constructs:
		return ""
	case slices.Contains([]string{"Map", "WeakMap"}, collection):
		return setMethod
	case slices.Contains([]string{"Set", "WeakSet"}, collection):
		return addMethod
	default:
		return ""
	}
}

// makesCollection reports whether a call makes a Map or a Set. It gives nothing but the new
// object, and never one of its entries: when these counted as the Set too, an add to it wrote
// to every one of them, also to the one entity for all values from outside, and so joined the
// lists of all functions of the program.
func (run *libraryRun) makesCollection() bool {
	return run.addingMethod() != ""
}

// throws reports whether the function throws its argument at a place of the program: in a
// generator, or where a Promise is awaited.
func (run *libraryRun) throws() bool {
	return run.name == "PromiseConstructor.reject" || strings.HasSuffix(run.name, memberSeparator+throwMember)
}

// throwGiven throws the arguments of such a function.
func (flow *programFlow) throwGiven(run *libraryRun) {
	if run.throws() {
		for _, argument := range run.call.arguments {
			flow.move(argument, flow.thrown)
		}
	}
}

// libraryRun finds how a function of the library behaves. One that is not in the list can
// do everything, and nothing shows that it ends.
func (flow *programFlow) libraryRun(call *callFlow, target *entity, name string) *libraryRun {
	behaviour, isListed := flow.ending[listedName(name)]
	isListed = isListed && behaviour.isPlainCall(call.site)

	if isListed {
		call.known = true
	} else {
		reason := name + " is not in the list of the functions that end"
		call.missing = append(call.missing, missingEnd{target: target, reason: reason})
		behaviour = behaving(runsCallbacks).runningOwn().makingSame().naming()
	}

	return &libraryRun{
		call: call, target: target.node, contents: nil, read: nil, name: name, behaviour: behaviour,
		isListed: isListed,
	}
}

// makeResult is the object that the call makes, and the cell of its contents.
func (flow *programFlow) makeResult(run *libraryRun) {
	made := flow.madeBy(run.call.site)
	made.named = made.named || run.behaviour.named
	run.contents = flow.member(made, elementsName)
	run.read = run.contents

	// The function converts neither its result nor, when it only reads its arguments, gives them.
	// The signatures of one function, such as String(value) and new String(value), share the cell:
	// a cell for each made them convert everything twice.
	switch {
	case run.isListed && run.behaviour.callbacks == readsCallbacks:
		run.read, _ = flow.result(run.call.site, run.contents, onlyRead)
	case run.isListed && run.behaviour.named:
		run.read, _ = flow.result(run.call.site, run.contents, readAndGiven)
	default:
	}

	if run.behaviour.callbacks != readsCallbacks {
		flow.move(run.read, run.contents)
	}

	if run.behaviour.simple || run.makesCollection() {
		flow.put(run.call.result, made)
	} else {
		flow.put(run.contents, made)
	}
}

// giveCallbacks is what the callbacks of the call get beside of its contents.
func (flow *programFlow) giveCallbacks(run *libraryRun) {
	if run.name == promiseFunction {
		// The function that makes a Promise gets nothing but the functions that settle it
		// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-executor).
		resolver := flow.resolver(run.call.site, run.contents)
		flow.put(flow.callbacksGetting(run.call.site, run.contents, newCell()).given, resolver)

		return
	}

	given := flow.callbacksAt(run.call.site, run.contents).given
	if !run.isListed {
		flow.put(given, flow.resolver(run.call.site, run.contents))
	}

	// A callback of a Promise can get everything that is thrown. Any other callback
	// gets what the function holds or makes.
	if strings.HasPrefix(run.name, promiseTypeName) || !run.isListed {
		flow.move(flow.grouped(flow.thrown), given)
	}
}

// keepArguments keeps every argument of a call whose contents nothing needs.
func (flow *programFlow) keepArguments(call *callFlow) {
	for _, argument := range call.arguments {
		flow.keepArgument(call, argument)
	}
}

// gatherValues adds the object of the call and its arguments to what the function reads.
func (flow *programFlow) gatherValues(run *libraryRun) {
	call, contents := run.call, run.contents

	if run.needsNoContents() {
		if run.behaviour.callbacks == keepsCallbacks {
			flow.keepArguments(call)
		}

		return
	}

	if run.behaviour.texts {
		flow.gatherPassed(run)

		return
	}

	flow.gatherReceivers(run)

	for position, argument := range call.arguments {
		flow.gatherArgument(run, position, argument)
	}

	if run.behaviour.reveals {
		flow.put(call.result, flow.unknown)
	}

	if run.name == resolversFunction {
		flow.put(contents, flow.resolver(call.site, contents))
	}
}

// gatherReceivers adds what the object of the call holds to the cells of a function that reads it.
func (flow *programFlow) gatherReceivers(run *libraryRun) {
	if run.behaviour.apart {
		return
	}

	flow.gatherReceiver(run, run.contents)

	if run.read != run.contents {
		flow.gatherReceiver(run, run.read)
	}
}

// gatherPassed is gatherValues for a function that converts its arguments to texts: it keeps
// them, or gives one of them back, and what the object of the call holds only when it finds
// something there. Each of many
// calls of append on one element got a copy of everything that the element holds.
func (flow *programFlow) gatherPassed(run *libraryRun) {
	if run.behaviour.raises == insertsNodes && flow.given == nil {
		flow.events.inserts[run.call.site] = true
	}

	if run.behaviour.callbacks == keepsCallbacks {
		flow.keepArguments(run.call)
	}

	if givesPrimitive(run.target) {
		return
	}

	if run.behaviour.apart {
		flow.gatherGiven(run)
	} else {
		flow.gatherReceiver(run, run.contents)
	}
}

// gatherGiven adds the arguments of the call themselves, and those that a spread gives.
func (flow *programFlow) gatherGiven(run *libraryRun) {
	for _, argument := range run.call.arguments {
		flow.move(argument, run.contents)

		if run.call.spread {
			flow.eachOrGroup(argument, func(held *entity) { flow.membersOf(held, run.contents) })
		}
	}
}

// needsNoContents reports whether nothing reads what the call gathers, because its
// function only keeps or compares its arguments and gives a number, a text or a boolean, such as
// push.
// Each of a thousand calls of push on one list got a copy of everything that the list holds.
func (run *libraryRun) needsNoContents() bool {
	behaviour := run.behaviour

	return run.isListed && givesPrimitive(run.target) &&
		(behaviour.callbacks == keepsCallbacks || behaviour.callbacks == readsCallbacks) &&
		behaviour.calls == "" && !behaviour.converts && !behaviour.texts && !behaviour.readsParts()
}

// readsParts reports whether a function reads or calls what its arguments hold.
func (function endingFunction) readsParts() bool {
	return function.deep || function.held || function.reveals || function.flattens
}

// gatherReceiver adds the object of the call to one of its cells. Object.keys and Array.from
// give nothing that is Object or Array, nor what the program wrote to one of its members.
func (flow *programFlow) gatherReceiver(run *libraryRun, into *valueCell) {
	if run.name == promiseFunction {
		// The constructor gives the new object to nobody.
		return
	}

	if flow.given == nil {
		flow.gather(run.call.receiver, into, run.behaviour)
		flow.moveFiltered(run.call.receiver, into, groupFilter{
			outside: false, library: false, packages: false, functions: false, classes: false, methods: true,
		})

		return
	}

	flow.each(run.call.receiver, func(held *entity) {
		if !held.isMethod() {
			flow.gather(flow.only(held), into, run.behaviour)
			flow.put(into, held)
		}
	})
}

// isMethod reports whether an entity is a function that the library declares.
func (held *entity) isMethod() bool {
	return held.kind == libraryEntity && shimast.IsFunctionLike(held.node)
}

// runGiven runs the functions that the call gets, and those that its object keeps.
func (flow *programFlow) runGiven(run *libraryRun) {
	call, contents := run.call, run.contents

	if run.behaviour.callbacks == runsCallbacks {
		flow.runCallbacks(call, contents, call.arguments)

		if run.read != contents {
			flow.move(flow.callbacksAt(call.site, contents).returned, run.read)
		}
	}

	if run.behaviour.held {
		flow.runCallbacks(call, contents, []*valueCell{contents})
		flow.dispose(call.site, contents)
	}
}

// noteTrees notes a call that reads a whole tree, or that makes a tree flat.
func (flow *programFlow) noteTrees(run *libraryRun) {
	if run.behaviour.deep && !slices.Contains(flow.trees, run.call.site) {
		flow.trees = append(flow.trees, run.call.site)
	}

	if run.behaviour.flattens {
		flow.flatten(run.call.site)
	}
}

const (
	// constructorSuffix ends the name of the type of a constructor.
	constructorSuffix = "Constructor"
	// assigningFunction writes the members of its later arguments to the first one.
	assigningFunction = "ObjectConstructor.assign"
	// promiseFunction gives its callback the functions that settle the new Promise.
	promiseFunction = "PromiseConstructor.new"
	// proxyFunction makes a Proxy.
	proxyFunction = "ProxyConstructor.new"
	// resolversFunction gives these functions back.
	resolversFunction = "PromiseConstructor.withResolvers"
)

// mix gives the members of every argument of Object.assign to the first one, and
// runs the setters of the first one.
func (flow *programFlow) mix(call *callFlow) {
	setsFields := flow.writeAssigned(call.site)

	for _, argument := range call.arguments {
		given := newCell()
		flow.put(given, flow.outside)
		flow.eachOrGroup(argument, func(held *entity) { flow.membersOf(held, given) })

		flow.each(call.arguments[settings.FirstArgument], func(target *entity) {
			if !setsFields {
				flow.refuseShared(call.site, target)
			}

			flow.writeListeners(call, target, given)
			flow.mixInto(call, target, argument, given)
		})
	}
}

// mixInto is mix for one target and one argument, whose members are given.
func (flow *programFlow) mixInto(call *callFlow, target *entity, argument, given *valueCell) {
	flow.each(argument, func(held *entity) {
		flow.put(target.copies, held)
		// It writes a member __proto__ as an assignment does.
		flow.move(flow.member(held, ancestorMember), target.parents)
		flow.move(flow.member(held, anyMember), target.parents)
	})
	flow.each(target.setters, func(accessor *entity) {
		flow.runHidden(
			call.site, accessor, call.arguments[settings.FirstArgument], []*valueCell{given}, flow.ignored,
		)
	})
}

// madeBy is the object that the library makes at a place. The names of its
// members are not known.
func (flow *programFlow) madeBy(site *shimast.Node) *entity {
	held, found := flow.made[site]
	if !found {
		held = newEntity(objectEntity, site)
		held.mixed = true
		flow.made[site] = held
	}

	return held
}

// givesPrimitive reports whether a declaration of the library gives a number, a
// text, a boolean or nothing, whatever its arguments are.
func givesPrimitive(declaration *shimast.Node) bool {
	if declaration.Type() == nil {
		return false
	}

	switch declaration.Type().Kind {
	case shimast.KindNumberKeyword, shimast.KindStringKeyword, shimast.KindBooleanKeyword, shimast.KindVoidKeyword,
		shimast.KindBigIntKeyword, shimast.KindTypePredicate:
		return true
	default:
		return false
	}
}

// membersOf adds the members of an entity to a cell, also those that it has from
// other entities.
func (flow *programFlow) membersOf(held *entity, into *valueCell) {
	switch {
	case flow.given != nil:
		flow.move(flow.contentsOf(held), into)
	case held.kind == groupEntity:
		flow.move(flow.groupContents(held), into)
	default:
		flow.move(flow.familyOf(held), into)
	}
}

// family tells watch of an entity, and of every entity whose members it has too.
func (flow *programFlow) family(held *entity, seen map[*entity]bool, watch func(owner *entity)) {
	if seen[held] {
		return
	}

	seen[held] = true

	watch(held)
	flow.each(held.parents, func(parent *entity) { flow.family(parent, seen, watch) })
	flow.each(held.copies, func(copied *entity) { flow.family(copied, seen, watch) })
}

// gather adds the members of the values of a cell to contents, and for a function
// that reads whole trees the members of those members too.
func (flow *programFlow) gather(value, contents *valueCell, behaviour endingFunction) {
	if flow.given == nil {
		flow.move(flow.groupContents(flow.groupOf(value)), contents)

		if behaviour.deep {
			flow.put(contents, flow.closedGroup(flow.groupOf(contents)))
		}

		return
	}

	flow.each(value, func(held *entity) { flow.membersOf(held, contents) })

	if behaviour.deep {
		flow.each(contents, func(held *entity) { flow.membersOf(held, contents) })
	}
}

// gatherArgument adds an argument to what a function of the library reads. A function that is
// called at once is no value of the result, and neither is a list of which a new object holds
// only the elements.
func (flow *programFlow) gatherArgument(run *libraryRun, position int, argument *valueCell) {
	call, behaviour := run.call, run.behaviour

	if behaviour.copies && position == settings.FirstArgument && !call.spread {
		flow.gatherElements(run, argument)

		return
	}

	flow.gather(argument, run.read, behaviour)

	switch behaviour.callbacks {
	case runsCallbacks, defersCallbacks:
		flow.moveFiltered(
			argument,
			run.read,
			groupFilter{
				outside:   false,
				library:   false,
				packages:  false,
				functions: true,
				classes:   false,
				methods:   false,
			},
		)
	default:
		flow.move(argument, run.read)
	}

	if behaviour.callbacks == keepsCallbacks {
		flow.keepArgument(call, argument)
	}
}

// gatherElements adds what a function reads out of a list or another iterable. A list from
// outside with a checked type such as number[] gives no object.
func (flow *programFlow) gatherElements(run *libraryRun, list *valueCell) {
	elements := newCell()
	flow.gather(list, elements, run.behaviour)
	flow.move(flow.iterate(run.call.site, list), elements)

	// A function that bind or Reflect.apply runs gets other arguments than those of its place.
	isPlain := run.call.site.Kind == shimast.KindCallExpression && slices.ContainsFunc(
		run.call.site.Arguments(),
		func(written *shimast.Node) bool { return flow.of(written) == list && flow.givesPrimitives(written) },
	)

	flow.moveFiltered(elements, run.read, groupFilter{
		outside: isPlain, library: false, packages: false, functions: false, classes: false, methods: false,
	})
}

// keepArgument lets the object of a call keep an argument and what the argument holds.
func (flow *programFlow) keepArgument(call *callFlow, argument *valueCell) {
	if flow.events.inserts[call.site] {
		flow.insert(call, argument)

		return
	}

	given := newCell()
	flow.move(argument, given)
	flow.eachOrGroup(argument, func(held *entity) { flow.membersOf(held, given) })
	flow.each(call.receiver, func(held *entity) {
		if flow.keepsArguments(held) {
			flow.move(given, flow.member(held, elementsName))
		}
	})
}

// callbacksAt are the calls of callbacks at a place.
func (flow *programFlow) callbacksAt(site *shimast.Node, contents *valueCell) *callbackRuns {
	return flow.callbacksGetting(site, contents, contents)
}

// callbacksGetting are calls of callbacks that get what given holds.
func (flow *programFlow) callbacksGetting(site *shimast.Node, contents, given *valueCell) *callbackRuns {
	runs, found := flow.callbacks[site]
	if found {
		return runs
	}

	runs = &callbackRuns{given: newCell(), returned: newCell(), entered: map[*entity]bool{}}
	flow.callbacks[site] = runs
	flow.move(given, runs.given)
	flow.move(flow.settle(site, runs.returned), contents)

	return runs
}

// runCallbacks runs the functions among some values of a call of the library that
// calls them before it returns, or in the queue of microtasks.
func (flow *programFlow) runCallbacks(call *callFlow, contents *valueCell, callbacks []*valueCell) {
	runs := flow.callbacksAt(call.site, contents)

	for _, argument := range callbacks {
		flow.each(argument, func(held *entity) { flow.runCallback(call.site, runs, held) })
	}
}

// runCallback runs one of the callbacks of a place once.
func (flow *programFlow) runCallback(site *shimast.Node, runs *callbackRuns, held *entity) {
	if held.kind == outsideEntity {
		flow.graph.callsAt(site).callsBack = true
	}

	if !isFunctionFromElsewhere(held) || runs.entered[held] {
		return
	}

	runs.entered[held] = true
	run := flow.newCall(site, newCell(), runs.returned)
	run.arguments, run.spread, run.receiver = []*valueCell{runs.given}, true, runs.given
	flow.enter(run, held)

	if flow.isCallable(site, held) {
		flow.calls = append(flow.calls, run)
	}
}

// isFunctionFromElsewhere reports whether an entity can be called. An object of the
// library, such as Math, cannot.
func isFunctionFromElsewhere(held *entity) bool {
	switch held.kind {
	case libraryEntity:
		return shimast.IsFunctionLike(held.node)
	case objectEntity, outsideEntity, resolverEntity:
		return false
	default:
		return true
	}
}

// isCallable reports whether a value that is given to the library can be a
// function: a value of a package that is declared as a number or an object
// without a call signature is not.
func (flow *programFlow) isCallable(site *shimast.Node, held *entity) bool {
	// A class without a constructor passes on arguments that are not written at the place.
	if held.kind != packageEntity || site.Kind != shimast.KindCallExpression && site.Kind != shimast.KindNewExpression {
		return true
	}

	return slices.ContainsFunc(site.Arguments(), func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement ||
			slices.Contains(flow.of(argument).expanded(), held) && flow.isDeclaredCallable(argument)
	})
}

// isDeclaredCallable reports whether the type of an expression can be the one of a function.
func (flow *programFlow) isDeclaredCallable(expression *shimast.Node) bool {
	given := flow.graph.analyzer.checker.GetTypeAtLocation(expression)

	return given == nil || flow.countSignatures(given, shimchecker.SignatureKindCall) > settings.EmptyLength ||
		given.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
}

// runOwn runs the methods of the project that a function of the library runs on
// what it gets: conversions, accessors, iterators, and what a class that extends
// a class of the library overrides.
func (flow *programFlow) runOwn(run *libraryRun) {
	call, behaviour := run.call, run.behaviour

	if callsSuper(call.site) {
		flow.touchArguments(call, behaviour)
		flow.runBySuper(call, behaviour)

		return
	}

	flow.convertPassed(run)

	for _, name := range listedNames(behaviour.calls) {
		given := newCell()
		if name == thenMethod {
			given = flow.settle(call.site, run.read)
		} else {
			flow.runMember(call.site, run.read, name, noArguments(), given)
		}

		flow.move(given, run.read)
		flow.move(given, run.contents)
	}

	flow.convertNumbers(call)

	flow.each(call.receiver, func(held *entity) { flow.runOverridden(call.site, behaviour, held) })

	for _, argument := range call.arguments {
		flow.each(argument, func(held *entity) { flow.runGivenOwn(call.site, behaviour, held) })
	}
}

// convertPassed runs the conversions of what a function gets.
func (flow *programFlow) convertPassed(run *libraryRun) {
	call, behaviour := run.call, run.behaviour

	if behaviour.texts {
		for _, argument := range call.arguments {
			flow.convertValue(call.site, argument)
		}
	}

	if behaviour.converts {
		flow.touchOf(call.site, run.read, behaviour)
		flow.touchArguments(call, behaviour)
	}
}

// runGivenOwn is runOverridden for an argument. A function of the list makes no object of a
// class that it gets, as push keeps the class: only its own object names the constructor
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-arrayspeciescreate). The methods of a text
// that split it make another regular expression of the class of the one that they get.
func (flow *programFlow) runGivenOwn(site *shimast.Node, behaviour endingFunction, held *entity) {
	if behaviour.constructs && flow.belongsToLibrary(held) {
		flow.construct(site, held)
	}

	switch {
	case behaviour.clause == "":
		flow.runOverridden(site, behaviour, held)
	case (behaviour.overrides || held.kind == classEntity) && flow.belongsToLibrary(held):
		flow.runOverriding(site, held)
	default:
	}
}

// callsSuper reports whether a call is super.method(): it runs the method of the library, and
// not the one of the class around it.
func callsSuper(site *shimast.Node) bool {
	if site.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(site.Expression())

	return isMemberAccess(callee) && callee.Expression().Kind == shimast.KindSuperKeyword
}

// runBySuper runs what the called method of the library runs of its own object, and makes the
// object that the method constructs.
func (flow *programFlow) runBySuper(call *callFlow, behaviour endingFunction) {
	name, _ := flow.accessedName(skipOuter(call.site.Expression()))
	running := runByMethod(name)
	behaviour.overrides = behaviour.overrides && len(running) == settings.EmptyLength && !runsNoOther()[name]

	flow.each(call.receiver, func(held *entity) {
		for _, member := range running {
			flow.runMemberOf(call.site, held, member, noArguments(), flow.ignored)
		}

		flow.runOverridden(call.site, behaviour, held)
	})
}

// runsNoOther are the methods of the library that a class can override and that run no other
// method of their own object: exec of a pattern
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexp.prototype.exec), then, and
// the text of a Date.
func runsNoOther() map[string]bool {
	return map[string]bool{execMethod: true, thenMethod: true, isoStringMethod: true, valueOfMember: true}
}

// touchArguments runs what the library runs on the arguments themselves: contents has only
// what is in them when the function calls its callbacks at once.
func (flow *programFlow) touchArguments(call *callFlow, behaviour endingFunction) {
	for _, argument := range call.arguments {
		touched, isNew := flow.result(call.site, argument, "touched")
		if isNew {
			touched.source = argument.source
			flow.move(argument, touched)
			flow.touchOf(call.site, touched, behaviour)
		}
	}
}

// convertNumbers runs the conversion of an object that an assertion passes as a
// number or a text, such as the index of at: a function of the library converts it.
func (flow *programFlow) convertNumbers(call *callFlow) {
	if call.spread || call.site.Kind != shimast.KindCallExpression && call.site.Kind != shimast.KindNewExpression {
		return
	}

	checker := flow.graph.analyzer.checker

	for _, argument := range call.site.Arguments() {
		current := checker.GetTypeAtLocation(argument)
		if isPrimitiveType(current) || isAnyType(current) {
			flow.convertValue(call.site, flow.of(argument))
		}
	}
}

// touch runs everything that the library can run on a value that it reads: its
// conversions, its accessors, toJSON and its iterator. What these give is read in
// turn.
func (flow *programFlow) touch(site *shimast.Node, value *valueCell) {
	if flow.touchMembers(site, value) {
		flow.move(flow.iterate(site, value), value)
	}
}

// touchOf is touch for a function of the library. One that reads a list by its places runs no
// iterator (https://tc39.es/ecma262/multipage/structured-data.html#sec-serializejsonarray).
func (flow *programFlow) touchOf(site *shimast.Node, value *valueCell, behaviour endingFunction) {
	if !behaviour.indexed {
		flow.touch(site, value)
	} else if flow.touchMembers(site, value) {
		flow.eachSettled(value, func(held *entity) { flow.elementsOf(held, value) })
	}
}

// touchMembers runs what touch runs apart from the iterator, and reports whether it is the
// first time.
func (flow *programFlow) touchMembers(site *shimast.Node, value *valueCell) bool {
	if _, isNew := flow.result(site, value, toJSONMember); !isNew {
		return false
	}

	flow.convertValue(site, value)
	flow.runMember(site, value, toJSONMember, noArguments(), value)
	flow.runGetters(site, value, value)

	return true
}

// runGetters runs all accessors of a value that give a value.
func (flow *programFlow) runGetters(site *shimast.Node, value, result *valueCell) {
	if flow.given != nil {
		flow.each(value, func(held *entity) {
			flow.eachGetter(held, func(accessor *entity) {
				flow.runHidden(site, accessor, flow.only(held), noArguments(), result)
			})
		})

		return
	}

	getters := flow.gettersOf(flow.groupOf(value))
	flow.runShared(site, getters)
	flow.move(getters.result, result)
}

// eachGetter tells watch of all getters of an entity, also of those that it has from
// others.
func (flow *programFlow) eachGetter(held *entity, watch func(accessor *entity)) {
	switch {
	case flow.given == nil:
		flow.each(flow.accessorsOf(held), watch)
	case held.origin != nil:
		// Every value from outside has the accessors, the parents and the copies of this one.
		flow.each(flow.accessorsOf(flow.outside), watch)
	default:
		flow.family(held, map[*entity]bool{}, func(owner *entity) { flow.each(owner.getters, watch) })
	}
}

// runOverridden runs the members of a class that override a member of the class
// of the library that it extends, and its constructor when the function makes a
// new object of the same class.
func (flow *programFlow) runOverridden(site *shimast.Node, behaviour endingFunction, held *entity) {
	isStatic := held.kind == classEntity
	if !flow.belongsToLibrary(held) {
		return
	}

	// Array.from and Promise.all make an object of the class that they are called on.
	if behaviour.species || isStatic {
		flow.construct(site, held)
	}

	if behaviour.overrides || isStatic {
		flow.runOverriding(site, held)
	}
}

// construct runs the constructor of the class of an entity.
func (flow *programFlow) construct(site *shimast.Node, held *entity) {
	flow.runHidden(site, flow.class(held.node).held, newCell(), noArguments(), flow.ignored)
}

// belongsToLibrary reports whether an entity is a class that extends a class of the
// library, or one of its objects.
func (flow *programFlow) belongsToLibrary(held *entity) bool {
	return (held.kind == classEntity || held.kind == objectEntity) && isClass(held.node) &&
		flow.extendsLibrary(held.node, map[*shimast.Node]bool{})
}

// runOverriding runs the members of a class, or of one of its objects, that override a
// member of the class of the library behind it, also those that it inherits.
func (flow *programFlow) runOverriding(site *shimast.Node, held *entity) {
	flow.family(held, map[*entity]bool{}, func(owner *entity) {
		if owner.node != nil && isClass(owner.node) && flow.belongsToLibrary(owner) {
			flow.runOverridingOf(site, held, owner.node)
		}
	})
}

// runOverridingOf runs those members that one class declares.
func (flow *programFlow) runOverridingOf(site *shimast.Node, held *entity, class *shimast.Node) {
	for _, member := range class.Members() {
		if isStaticMember(member) == (held.kind == classEntity) && flow.overridesLibrary(class, member) {
			flow.runWritten(site, held, member)
		}
	}
}

// runWritten runs the code of a member of a class, or the function that a field gets.
func (flow *programFlow) runWritten(site *shimast.Node, held *entity, member *shimast.Node) {
	written := newCell()
	if isCode(member) {
		flow.put(written, flow.function(member).held)
	} else {
		flow.move(flow.of(member.Initializer()), written)
	}

	flow.each(written, func(target *entity) {
		if target.kind == functionEntity {
			flow.runHidden(site, target, flow.only(held), []*valueCell{flow.only(flow.outside)}, flow.ignored)
		}
	})
}

// extendsLibrary reports whether a class extends, at any distance, a class of the
// library or something that is not known.
func (flow *programFlow) extendsLibrary(class *shimast.Node, seen map[*shimast.Node]bool) bool {
	heritage := baseExpression(class)
	if heritage == nil || seen[class] {
		return false
	}

	seen[class] = true
	declarations := flow.declarationsOf(skipOuter(heritage))

	return len(declarations) == settings.EmptyLength || slices.ContainsFunc(
		declarations, func(declaration *shimast.Node) bool {
			return !isClass(declaration) || flow.isForeign(declaration) || flow.extendsLibrary(declaration, seen)
		},
	)
}

// isMemberWithCode reports whether a member of a class is a method, an accessor or a field with a
// value: what a class can put in the place of a member of the library.
func isMemberWithCode(member *shimast.Node) bool {
	if member.Kind == shimast.KindPropertyDeclaration {
		return member.Initializer() != nil
	}

	return isCode(member) && member.Kind != shimast.KindConstructor
}

// overridesLibrary reports whether a member of a class has the name of a member
// of the class that it extends.
func (flow *programFlow) overridesLibrary(class, member *shimast.Node) bool {
	if !isMemberWithCode(member) {
		return false
	}

	name, known := flow.memberName(member.Name())
	if !known || strings.HasPrefix(name, symbolPrefix) {
		return true
	}

	checker := flow.graph.analyzer.checker

	extended := baseClause(class)
	if isStaticMember(member) {
		extended = baseExpression(class)
	}

	base := checker.GetTypeAtLocation(extended)

	return base == nil || shimchecker.Checker_getTypeOfPropertyOfType(checker, base, name) != nil
}
