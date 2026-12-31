package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// This file says what a method of an array, a Set or a Map gives back. For the calls of
// the program it is enough that a function of the library can give everything that it
// gets. The search for two expressions that stand for one list needs more: otherwise the
// element that find gives could be the list itself. The clauses stand in endingFunctions.
type collectionResult int

const (
	// givesEverything is a function that is not told apart here.
	givesEverything collectionResult = iota
	// givesElement is a function that gives an element of the collection, such as find.
	givesElement
	// givesReceiver is a function that gives the collection itself, such as sort.
	givesReceiver
	// givesList is a function that makes an array with elements of the collection, of the
	// arguments or of the callback, such as map.
	givesList
	// givesEntries is a function that gives pairs of a key and a value.
	givesEntries
	// givesNumber is a function that gives the new length, such as push.
	givesNumber
)

// collectionMethod is what the flow knows about such a method.
type collectionMethod struct {
	result collectionResult
	// stores says that the collection holds the arguments after the call, and adds that
	// the new array does.
	stores bool
	adds   bool
	// flattens says that the elements of a list in the collection are elements of the
	// new array.
	flattens bool
}

// collectionMethods are the methods that are told apart, by their name.
func collectionMethods() map[string]collectionMethod {
	methods := map[string]collectionMethod{}

	for _, group := range []struct {
		names  string
		method collectionMethod
	}{
		{"at find findLast get pop shift", collectionMethod{
			result: givesElement, stores: false, adds: false, flattens: false,
		}},
		{"copyWithin reverse sort", collectionMethod{
			result: givesReceiver, stores: false, adds: false, flattens: false,
		}},
		{"add fill set", collectionMethod{result: givesReceiver, stores: true, adds: false, flattens: false}},
		{"push unshift", collectionMethod{result: givesNumber, stores: true, adds: false, flattens: false}},
		{"entries", collectionMethod{result: givesEntries, stores: false, adds: false, flattens: false}},
		{"filter keys map slice toReversed toSorted values", collectionMethod{
			result: givesList, stores: false, adds: false, flattens: false,
		}},
		{"toSpliced with", collectionMethod{result: givesList, stores: false, adds: true, flattens: false}},
		{"splice", collectionMethod{result: givesList, stores: true, adds: false, flattens: false}},
		{"flat flatMap", collectionMethod{result: givesList, stores: false, adds: false, flattens: true}},
		{"concat", collectionMethod{result: givesList, stores: false, adds: true, flattens: true}},
	} {
		for _, name := range listedNames(group.names) {
			methods[name] = group.method
		}
	}

	return methods
}

// collectionMethod is what a function of the library is known to give. A class of the
// project that extends a collection can have a method of its own with this name.
func (flow *programFlow) collectionMethod(name string) collectionMethod {
	owner, method, _ := strings.Cut(name, memberSeparator)
	if flow.given == nil || flow.ownLists || !slices.Contains([]string{
		arrayTypeName, readonlyArrayTypeName, mapTypeName, readonlyMapTypeName, setTypeName, readonlySetTypeName,
	}, owner) {
		return collectionMethod{result: givesEverything, stores: false, adds: false, flattens: false}
	}

	return flow.given.collections[method]
}

// runCollection follows a method of a collection that is told apart, and reports whether
// the function is one.
func (flow *programFlow) runCollection(run *libraryRun) bool {
	method := flow.collectionMethod(run.name)
	if method.result == givesEverything {
		return false
	}

	call := run.call
	run.contents = newCell()
	run.read = run.contents

	switch method.result {
	case givesList:
		list := flow.listOf(call.site, run.contents)
		run.contents = flow.member(list, elementsName)
		flow.put(call.result, list)
	case givesEntries:
		flow.put(call.result, flow.listOf(call.site, flow.only(flow.pairOf(call.site, run.contents))))
	default:
	}

	flow.each(call.receiver, func(held *entity) { flow.elementsOf(held, run.contents) })
	flow.storeArguments(run, method)
	flow.giveCollection(run)
	flow.runGiven(run)
	flow.runOwn(run)

	if method.flattens {
		flow.each(run.contents, func(held *entity) { flow.elementsOf(held, run.contents) })
	}

	switch method.result {
	case givesElement:
		flow.move(run.contents, call.result)
	case givesReceiver:
		flow.move(call.receiver, call.result)
	default:
	}

	return true
}

// pairOf is an entry that entries gives: its key and its value are elements of the
// collection.
func (flow *programFlow) pairOf(site *shimast.Node, elements *valueCell) *entity {
	pair, found := flow.given.pairs[site]
	if !found {
		pair = newEntity(objectEntity, site)
		pair.mixed = true
		flow.given.pairs[site] = pair
	}

	flow.move(elements, flow.member(pair, elementsName))

	return pair
}

// giveCollection is what the callbacks of the call get: the elements, the collection, and
// the argument that is their this.
func (flow *programFlow) giveCollection(run *libraryRun) {
	given := flow.callbacksAt(run.call.site, run.contents).given

	flow.move(run.contents, given)
	flow.move(run.call.receiver, given)

	for _, argument := range run.call.arguments {
		flow.move(argument, given)
	}
}

// storeArguments gives the arguments to the collection or to the new array.
func (flow *programFlow) storeArguments(run *libraryRun, method collectionMethod) {
	for _, argument := range run.call.arguments {
		if method.stores {
			flow.each(run.call.receiver, func(held *entity) { flow.move(argument, flow.member(held, elementsName)) })
		}

		if method.adds {
			flow.move(argument, run.contents)
		}
	}
}

// storeEntries gives a new Map the keys and the values of the entries that its constructor
// reads.
func (flow *programFlow) storeEntries(run *libraryRun) {
	if flow.given == nil || !slices.Contains(
		[]string{mapTypeName + newMember, weakMapTypeName + newMember}, run.name,
	) {
		return
	}

	for _, argument := range run.call.arguments {
		entries := flow.iterate(run.call.site, argument)
		flow.each(entries, func(entry *entity) { flow.membersOf(entry, run.contents) })
	}
}

// newMember is the end of the name of a constructor of the library.
const newMember = "Constructor" + memberSeparator + "new"

// readsMethod reports whether a use reads a method that the library declares and that is in the
// list of those that end, or calls any one of the library. An object that the library made has
// it from its prototype, so none of its elements is it, unless the program names its members.
func (flow *programFlow) readsMethod(held *entity, use *memberUse) bool {
	return !held.named && flow.isMethodOfLibrary(use)
}

// isMethodOfLibrary is readsMethod without the object.
func (flow *programFlow) isMethodOfLibrary(use *memberUse) bool {
	return !use.hidden && use.platform && (use.method || flow.given != nil &&
		use.site.Kind == shimast.KindPropertyAccessExpression && callOf(use.site) != nil)
}

// keepsArguments reports whether an object of the library keeps the arguments of a call. An
// object such as Object or JSON does not.
func (flow *programFlow) keepsArguments(held *entity) bool {
	return flow.given == nil || held.kind != libraryEntity
}
