package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// visitedWalk is a loop or a recursion that keeps the values which it has visited in a Set or in a
// Map. It ends on every graph when a step that goes on puts a value into the Set that was not in it
// (visitedtests.go), nothing takes one out, and only finitely many values can come into it: those
// that were there when the walk started, because the walk makes no new one (visitedvalues.go). The
// number of the values that are not visited yet then falls with each such step
// (https://web.mit.edu/6.S057/fall26/classes/16-loops-inductive-data/).
type visitedWalk struct {
	found *structures
	// loop is nil for a recursion.
	loop *shimast.Node
	// codes run while the walk runs.
	codes map[*shimast.Node]bool
	// values remembers which values were there before the walk. An answer that is still searched
	// counts as proven: it is about an earlier moment of the walk.
	values map[valueQuestion]bool
	// questions counts them, also those that are asked again.
	questions int
	// isEverything says that all functions can run while the walk runs, because it waits.
	isEverything bool
}

// newVisitedWalk finds the code that runs between the first step of a walk and its last one. What only
// code outside of the program does is counted while a loop runs, and fills the stack in a recursion.
func (found *structures) newVisitedWalk(loop *shimast.Node, starts []*shimast.Node) *visitedWalk {
	walk := &visitedWalk{
		found: found, loop: loop, codes: nil, isEverything: false, values: map[valueQuestion]bool{},
		questions: settings.EmptyLength,
	}
	walk.codes = found.reachedBy(starts)

	if walk.givesFunctions() {
		walk.codes = found.reachedBy(slices.Concat(starts, found.handedFunctions()))
	}

	walk.isEverything = loop != nil && (waitsIn(loop) || pausesIn(loop)) || walk.waits() ||
		loop == nil && slices.ContainsFunc(starts, makesGenerator)

	return walk
}

// waits reports whether a code of the walk is async: other code of the program runs while it waits.
func (walk *visitedWalk) waits() bool {
	for code := range walk.codes {
		if isAsync(code) {
			return true
		}
	}

	return false
}

// waitsIn reports whether code waits.
func waitsIn(code *shimast.Node) bool {
	waits := func(node *shimast.Node) bool {
		return node.Kind == shimast.KindAwaitExpression ||
			node.Kind == shimast.KindForOfStatement && node.AsForInOrOfStatement().AwaitModifier != nil
	}

	return waits(code) || hasPart(code, waits)
}

// givesFunctions reports whether the walk calls code that the program does not show. This code can run
// each function that it got from the program.
func (walk *visitedWalk) givesFunctions() bool {
	for site := range walk.found.openCalls() {
		if walk.has(site) {
			return true
		}
	}

	return false
}

// openCalls are the calls that can run a function which the program does not show.
func (found *structures) openCalls() map[*shimast.Node]bool {
	if found.openSites == nil {
		found.openSites = map[*shimast.Node]bool{}

		for site, calls := range found.analyzer.recursion.graph.calls {
			if found.analyzer.callsUnknown(site, calls) {
				found.openSites[site] = true
			}
		}
	}

	return found.openSites
}

// handedFunctions are the functions that the program gave to code outside of it.
func (found *structures) handedFunctions() []*shimast.Node {
	var functions []*shimast.Node

	for _, held := range found.analyzer.givenFlow().given.kept.expanded() {
		if held.kind == functionEntity && isCode(held.node) {
			functions = append(functions, held.node)
		}
	}

	return functions
}

// has reports whether a place can run while the walk runs.
func (walk *visitedWalk) has(place *shimast.Node) bool {
	if walk.loop != nil && runsInRounds(place, walk.loop) {
		return true
	}

	return walk.isEverything && outerFunction(place) != nil ||
		walk.codes[walk.found.analyzer.recursion.graph.runner(place)]
}

// codesIn are the codes that a loop runs: those of its calls, and the functions that stand in it.
func (found *structures) codesIn(loop *shimast.Node) []*shimast.Node {
	graph := found.analyzer.recursion.graph

	var codes []*shimast.Node

	for _, run := range graph.runsOf(graph.runner(loop)) {
		if isInside(run.site, loop) {
			codes = append(codes, run.code)
		}
	}

	hasPart(loop, func(node *shimast.Node) bool {
		if isCode(node) && !graph.isInlined(node) {
			codes = append(codes, node)
		}

		return false
	})

	return codes
}

// isOneSet reports whether an expression stands for a Set or a Map of the library that every step of
// the walk shares: a variable that a loop never changes, or one of the finitely many that were made
// before the walk.
func (walk *visitedWalk) isOneSet(kept *shimast.Node) bool {
	analyzer := walk.found.analyzer

	if !walk.isLibrarySet(kept) {
		return false
	}

	if symbol := analyzer.variableOf(kept); walk.loop != nil && symbol != nil && symbol.ValueDeclaration() != nil &&
		!walk.found.getsOtherValues(symbol) && isOwnVariable(symbol, walk.loop) &&
		!runsInRounds(symbol.ValueDeclaration(), walk.loop) {
		return true
	}

	return walk.found.everySource(kept, func(source *shimast.Node) bool {
		return !walk.has(source) || isParameterOrField(source) || walk.isUnusedDefault(source)
	})
}

// isParameterOrField reports whether a source of a search is one that code outside of the program fills.
func isParameterOrField(source *shimast.Node) bool {
	return source.Kind == shimast.KindParameter || isMemberAccess(source)
}

// isLibrarySet reports whether an expression can only be a Set or a Map with the methods of the
// library. What a caller outside of the program gives counts as one.
func (walk *visitedWalk) isLibrarySet(kept *shimast.Node) bool {
	analyzer := walk.found.analyzer
	current := analyzer.presentType(kept)

	return walk.isTyped(current, append(collections(), readonlySetTypeName, readonlyMapTypeName)...) &&
		analyzer.replacedOperationOf(kept, insertingMethods()...) == "" &&
		analyzer.replacedOperationOf(kept, hasMethod, getMethod, deleteMethod, clearMethod) == "" &&
		!walk.replacesOperation(kept) &&
		walk.found.everySource(kept, func(source *shimast.Node) bool {
			return isParameterOrField(source) || walk.makesCollection(source)
		})
}

// replacesOperation reports whether the program writes one of the methods that the proof relies on into
// an object that can be a Set or a Map, or into the prototype of one. Object.assign and the like are
// found by replacedOperationOf.
func (walk *visitedWalk) replacesOperation(kept *shimast.Node) bool {
	analyzer, index := walk.found.analyzer, walk.found.storesIndex()
	objects := walk.heldBy(kept)

	canReplace := func(stored storedPlace) bool {
		if !isMemberAccess(stored.place) {
			return false
		}

		current := analyzer.presentType(stored.object)

		return saysNothing(current) || analyzer.isPrototype(stored.object) ||
			walk.isTyped(current, collections()...) || walk.meets(stored.object, objects)
	}

	return slices.ContainsFunc(append(insertingMethods(), hasMethod, getMethod, deleteMethod, clearMethod),
		func(method string) bool { return slices.ContainsFunc(index.named[method], canReplace) },
	) || slices.ContainsFunc(index.unnamed, func(stored storedPlace) bool {
		return isMemberAccess(stored.place) && analyzer.isPrototype(stored.object)
	})
}

// makesCollection reports whether a place is new Set or the like with a class of the library.
func (walk *visitedWalk) makesCollection(made *shimast.Node) bool {
	return made != nil && made.Kind == shimast.KindNewExpression &&
		slices.ContainsFunc(collections(), func(name string) bool {
			return walk.found.isLibraryObject(made.Expression(), name)
		})
}

// isUnusedDefault reports whether a value is the default of a parameter that every call of the walk
// gives a value of its own.
func (walk *visitedWalk) isUnusedDefault(value *shimast.Node) bool {
	parameter := withOuter(value).Parent
	if parameter == nil || parameter.Kind != shimast.KindParameter || parameter.Initializer() == nil ||
		skipOuter(parameter.Initializer()) != value {
		return false
	}

	callers := walk.callersIn(parameter.Parent)

	return len(callers) > settings.EmptyLength && !slices.ContainsFunc(callers, func(run graphRun) bool {
		argument := walk.found.argumentOf(run, parameter)

		return argument.value == nil || walk.canBeMissing(argument.value)
	})
}

// canBeMissing reports whether an expression can be undefined. A parameter with a default value never
// is as long as nothing else writes it.
func (walk *visitedWalk) canBeMissing(expression *shimast.Node) bool {
	return !walk.isSurelyThere(expression, onlyKinds(undefinedKind))
}

// callersIn are the calls of a function that run in the walk.
func (walk *visitedWalk) callersIn(function *shimast.Node) []graphRun {
	return slices.DeleteFunc(slices.Clone(walk.found.edges.callersOf(codeOf(function))), func(run graphRun) bool {
		return !walk.has(run.site)
	})
}

// heldBy are the objects that an expression can stand for, without groups of them.
func (walk *visitedWalk) heldBy(expression *shimast.Node) []*entity {
	return expandedOf(walk.found.analyzer.objectsOf(expression))
}

func expandedOf(objects []*entity) []*entity {
	cell := newCell()
	cell.inOrder = objects

	return cell.expanded()
}

// meets reports whether the object that a place of the program stores into can be one of some others.
func (walk *visitedWalk) meets(object *shimast.Node, others []*entity) bool {
	return walk.found.canStoreInto(object, others)
}

// canStoreInto is meets for every place of the program.
func (found *structures) canStoreInto(object *shimast.Node, others []*entity) bool {
	if object == nil || len(others) == settings.EmptyLength {
		return true
	}

	objects := found.analyzer.objectsOf(object)

	return len(objects) == settings.EmptyLength || slices.ContainsFunc(objects, func(held *entity) bool {
		return found.analyzer.givenFlow().meetsAny(held, others)
	})
}

// keepsVisited reports whether nothing in the walk takes a value out of a Set or a Map.
func (walk *visitedWalk) keepsVisited(kept *shimast.Node) bool {
	index, objects := walk.found.storesIndex(), walk.heldBy(kept)

	return !slices.ContainsFunc(index.general, walk.has) &&
		!slices.ContainsFunc(index.removals, func(removal storedPlace) bool {
			return walk.has(removal.place) && walk.meets(removal.object, objects)
		})
}
