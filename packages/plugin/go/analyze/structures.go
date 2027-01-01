package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// structures proves that a walk along the parts of a value ends. A value without a
// cycle has a height: the length of the longest way down along the parts that the
// walk follows. A part that is read by its name is lower than the object that has it,
// and no height is below zero. So a walk ends when three things hold for the names
// that it follows: every value that the program gives to it has no cycle
// (structurevalues.go), nothing in the program writes one of these parts after its
// object was made (structurewrites.go), and every step goes to a part
// (structuresteps.go). What other programs give is checked when a function starts.
type structures struct {
	analyzer *Analyzer
	// changesOfTrees says for each code what it does with the nodes of a page.
	changesOfTrees map[*shimast.Node]treeChange
	// index are the places of the program that read or write parts.
	index *partIndex
	// stores are the places of the program that store values (storesIndex).
	stores *storeIndex
	// openSites remembers the calls that can run a function which the program does not show.
	openSites map[*shimast.Node]bool
	// codeParts remembers what a node runs (partOfCode).
	codeParts map[*shimast.Node]*codePart
	// unchanged remembers for a set of names which place can change a part.
	unchanged map[string]*partChanges
	// edges are the edges of the call graph that a proof has to look at.
	edges *runIndex
	// cycles remembers which values were found to have no cycle.
	cycles map[cycleQuestion]*obstacle
	// reached is the last answer of reachedBy for a recursion.
	reached reachedCodes
	// visited is the last answer of recursionVisited.
	visited *visitedRecursion
	// states remembers what each call of a recursion does with the parameters (statesOf).
	states map[graphRun][]stateChange
	// shared remembers the variables that alone hold a list.
	shared map[*shimast.Symbol]*variableList
	// filled remembers what the variables with a list get after their declaration.
	filled map[*shimast.Symbol]*filledContents
	// literals remembers the literal of each constant that literalOf was asked for.
	literals map[*shimast.Symbol]*shimast.Node
	// results and puts remember what a function gives back, and puts into a parameter (helperPath).
	results map[*shimast.Node]helperPath
	puts    map[*shimast.Node]helperPath
	// loops are the loops that get a check in front of them, with the value to check.
	loops map[*shimast.Node]loopStructure
	known map[string]*structureObligation
	// runners are the codes that run each code (runningWith).
	runners map[*shimast.Node][]*shimast.Node
	// givenInCall are the values that other programs can have while the call that made them runs.
	givenInCall *publishedValues
	// asked are the obligations in the order in which they were found.
	asked []*structureObligation
	// proven are the parts of the call graph that end because of a structure.
	proven []*recursivePart
	// pageWalks are the walks along the nodes of a page that the emitted code counts.
	pageWalks []*pageWalk
	// settled is the number of the obligations that are proven or reported.
	settled int
}

// Methods of the library whose names stand in more than one list of this package.
const (
	findIndexMethod     = "findIndex"
	findLastIndexMethod = "findLastIndex"
	isArrayMethod       = "isArray"
	stringifyMethod     = "stringify"
	descriptorMethod    = "getOwnPropertyDescriptor"
	prototypeMethod     = "getPrototypeOf"
	getterDefiner       = "__defineGetter__"
)

// obstacle is a place that keeps a proof from being made, and what it does.
type obstacle struct {
	node   *shimast.Node
	reason string
}

func newStructures(analyzer *Analyzer) *structures {
	found := &structures{
		analyzer: analyzer, index: nil, stores: nil, openSites: nil,
		codeParts: map[*shimast.Node]*codePart{}, unchanged: map[string]*partChanges{},
		edges:  nil,
		cycles: map[cycleQuestion]*obstacle{}, reached: reachedCodes{part: nil, codes: nil},
		visited: nil, states: map[graphRun][]stateChange{}, filled: map[*shimast.Symbol]*filledContents{},
		literals: map[*shimast.Symbol]*shimast.Node{},
		results:  map[*shimast.Node]helperPath{}, puts: map[*shimast.Node]helperPath{},
		shared: map[*shimast.Symbol]*variableList{}, asked: nil, known: map[string]*structureObligation{},
		settled: settings.EmptyLength, proven: nil, loops: map[*shimast.Node]loopStructure{},
		givenInCall: nil, runners: nil, pageWalks: nil, changesOfTrees: nil,
	}

	found.edges = newRunIndex(analyzer.recursion.graph, found.isCovered)

	return found
}

// isCovered reports whether an edge says that list.map(walk) calls walk with walk itself as
// its argument, and another edge says that it gets the elements of the list. The graph
// adds the first one where it does not know the members of a value. A function has none of
// the fields that a walk follows, so it is not higher than the list.
func (found *structures) isCovered(run graphRun) bool {
	if !run.direct {
		return false
	}

	given := found.callbackCall(run.site)
	other := graphRun{from: run.from, code: run.code, site: run.site, direct: false}

	return given != nil && given.position == settings.FirstArgument && found.isCallback(given, run.code) &&
		found.analyzer.recursion.graph.has(other)
}

// runsOf are the edges of a part of the call graph that a proof has to look at.
func (found *structures) runsOf(part *recursivePart) []graphRun {
	return slices.DeleteFunc(slices.Clone(part.runs), found.isCovered)
}

// describe names a place in a message.
func (found *structures) describe(place *obstacle) string {
	file := sourceFileOf(place.node)

	return placeText(file, place.node) + " at " + found.analyzer.location(file, place.node) + " " + place.reason
}

// withNames is a sorted list of names without a repetition.
func withNames(names []string, others ...string) []string {
	joined := slices.Concat(names, others)
	slices.Sort(joined)

	return slices.Compact(joined)
}

// keyOf is one text for a list of names. No name of a field that a proof follows has
// this character.
// everyField stands in a list of names for each field that an object has of its own, as Object.values
// reads them.
const everyField = "*"

// isWalked reports whether a walk over fields with some names reads a field.
func isWalked(names []string, name string) bool {
	return slices.Contains(names, name) || slices.Contains(names, everyField)
}

func keyOf(names []string) string { return strings.Join(names, "\x00") }

// mayHoldList reports whether a value of a type can be an array.
func (analyzer *Analyzer) mayHoldList(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.mayHoldList)
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		// A value of the type has the members of all parts together.
		return analyzer.looksLikeList(current) || slices.ContainsFunc(current.Types(), analyzer.canBeAnyList)
	case isPrimitiveType(current) || current.Flags()&shimchecker.TypeFlagsNever != noFlags:
		return false
	default:
		// An array has no call signature, so no function type stands for one.
		return analyzer.canBeAnyList(current) ||
			!analyzer.isCallableType(current) && analyzer.looksLikeList(current)
	}
}

// canBeAnyList reports whether a type is one of a list, or says nothing about its values.
func (analyzer *Analyzer) canBeAnyList(current *shimchecker.Type) bool {
	return isUnknownType(current) || analyzer.isArrayLike(current) ||
		current.Flags()&shimchecker.TypeFlagsNonPrimitive != noFlags
}

// looksLikeList reports whether an object type asks for nothing that an array lacks: a
// value of the type can then be one. An array may lack an optional member.
func (analyzer *Analyzer) looksLikeList(current *shimchecker.Type) bool {
	return !slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(current), func(property *shimast.Symbol) bool {
		return property.Flags()&shimast.SymbolFlagsOptional == noFlags &&
			!slices.Contains(listMembers(), property.Name())
	})
}

// listMembers are names that an array has. A type with only such members can stand for
// an array; a type with another name of its own cannot.
func listMembers() []string {
	return append([]string{
		lengthProperty, "at", indexOfMethod, includesMethod, lastIndexOfMethod, joinMethod, toLocaleStringMember,
		toStringMember, copyWithinMethod, reduceMethod, reduceRightMethod, findIndexMethod, findLastIndexMethod,
		entriesMethod, keysMethod, valuesMethod, popMethod, shiftMethod, sortMethod, reverseMethod, concatMethod,
		toSplicedMethod, withMethod, flatMethod,
	}, slices.Concat(growingListMethods(), listsOfParts(), partsOfLists(), callbackMethods())...)
}

// growingListMethods put values into an array.
func growingListMethods() []string {
	return []string{pushMethod, unshiftMethod, spliceMethod, fillMethod}
}

// listsOfParts give a new array that has only elements of the one they are called on.
func listsOfParts() []string {
	return []string{filterMethod, sliceMethod, toReversedMethod, "toSorted"}
}

// partsOfLists give an element of the array that they are called on, or undefined.
func partsOfLists() []string {
	return []string{"at", findMethod, findLastMethod, popMethod, shiftMethod}
}

// callbackMethods call the function that they get with the elements of the array as its
// first argument, before they return.
func callbackMethods() []string {
	return []string{
		forEachMethod, mapMethod, filterMethod, someMethod, everyMethod, findMethod, findLastMethod, flatMapMethod,
		findIndexMethod, findLastIndexMethod,
	}
}
