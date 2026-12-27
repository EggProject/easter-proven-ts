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
	// index are the places of the program that read or write parts.
	index *partIndex
	// unchanged remembers for a set of names which place can change a part.
	unchanged map[string]*obstacle
	// callers are the edges of the call graph by the code that they run, and sites
	// the same edges by the place of the call.
	callers map[*shimast.Node][]codeRun
	sites   map[*shimast.Node][]codeRun
	// cycles remembers which values were found to have no cycle.
	cycles map[cycleQuestion]*obstacle
	// loops are the loops that get a check in front of them, with the value to check.
	loops map[*shimast.Node]loopStructure
	known map[string]*structureObligation
	// asked are the obligations in the order in which they were found.
	asked []*structureObligation
	// proven are the parts of the call graph that end because of a structure.
	proven []*recursivePart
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
		analyzer: analyzer, index: nil, unchanged: map[string]*obstacle{},
		callers: map[*shimast.Node][]codeRun{}, sites: map[*shimast.Node][]codeRun{},
		cycles: map[cycleQuestion]*obstacle{}, asked: nil, known: map[string]*structureObligation{},
		settled: settings.EmptyLength, proven: nil, loops: map[*shimast.Node]loopStructure{},
	}

	for _, runs := range analyzer.recursion.graph.runs {
		for _, run := range slices.DeleteFunc(slices.Clone(runs), found.isCovered) {
			found.callers[run.code] = append(found.callers[run.code], run)
			found.sites[run.site] = append(found.sites[run.site], run)
		}
	}

	found.sortRuns()

	return found
}

// sortRuns puts the edges into the order of the program, so that every run gives the same
// messages.
func (found *structures) sortRuns() {
	graph := found.analyzer.recursion.graph

	for _, runs := range found.callers {
		slices.SortStableFunc(runs, func(left, right codeRun) int { return graph.order(left.site, right.site) })
	}

	for _, runs := range found.sites {
		slices.SortStableFunc(runs, func(left, right codeRun) int { return graph.order(left.code, right.code) })
	}
}

// isCovered reports whether an edge says that list.map(walk) calls walk with walk itself as
// its argument, and another edge says that it gets the elements of the list. The graph
// adds the first one where it does not know the members of a value. A function has none of
// the fields that a walk follows, so it is not higher than the list.
func (found *structures) isCovered(run codeRun) bool {
	if !run.direct {
		return false
	}

	given := found.callbackCall(run.site)
	other := codeRun{from: run.from, code: run.code, site: run.site, direct: false}

	return given != nil && given.position == settings.FirstArgument && found.isCallback(given, run.code) &&
		found.analyzer.recursion.graph.known[other]
}

// runsOf are the edges of a part of the call graph that a proof has to look at.
func (found *structures) runsOf(part *recursivePart) []codeRun {
	return slices.DeleteFunc(slices.Clone(part.runs), found.isCovered)
}

// describe names a place in a message.
func (found *structures) describe(place *obstacle) string {
	file := sourceFileOf(place.node)

	return shortened(file, place.node) + " at " + found.analyzer.location(file, place.node) + " " + place.reason
}

// withNames is a sorted list of names without a repetition.
func withNames(names []string, others ...string) []string {
	joined := slices.Concat(names, others)
	slices.Sort(joined)

	return slices.Compact(joined)
}

// keyOf is one text for a list of names. No name of a field that a proof follows has
// this character.
func keyOf(names []string) string { return strings.Join(names, "\x00") }

// mayHoldList reports whether a value of a type can be an array.
func (analyzer *Analyzer) mayHoldList(current *shimchecker.Type) bool {
	switch {
	case current == nil || isUnknownType(current) && current.Flags()&shimchecker.TypeFlagsUnion == noFlags:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.mayHoldList)
	case isPrimitiveType(current) || current.Flags()&shimchecker.TypeFlagsNever != noFlags:
		return false
	case analyzer.isArrayLike(current) || current.Flags()&shimchecker.TypeFlagsNonPrimitive != noFlags:
		return true
	default:
		return analyzer.looksLikeList(current)
	}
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
		lengthProperty, "at", indexOfMethod, includesMethod, "lastIndexOf", joinMethod, toLocaleStringMember,
		"toString", copyWithinMethod, reduceMethod, reduceRightMethod, findIndexMethod, findLastIndexMethod,
		entriesMethod, keysMethod, valuesMethod, popMethod, shiftMethod, sortMethod, reverseMethod, concatMethod,
		toSplicedMethod, withMethod,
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
