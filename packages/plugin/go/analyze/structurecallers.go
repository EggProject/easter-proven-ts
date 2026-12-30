package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A walk that a caller from outside starts looks for a cycle before its first statement.
// This says nothing about what the walk itself does afterwards: when the caller gives the
// list tree.children a second time as another parameter, a push into this parameter closes
// a cycle behind the check. No name in the program shows that the two are one list, so the
// search for the names (unchangedNames) does not find it. A loop counts its rounds and
// stops. A recursion has no such count.

const changesGivenList = "can put something into a list that a caller can also give as a part of the walked value"

// changedOnWalk is the first place that can change the walked parts, or nil when no place can.
func (found *structures) changedOnWalk(part *recursivePart, names []string) *obstacle {
	if changed := found.unchangedFor(names, found.runsInCalls(part)); changed != nil {
		return changed
	}

	return found.changedByCaller(part, names)
}

// changedByCaller is the first place that runs after the check for a cycle and before the
// end of a walk, and puts an object into a list that another program can give as a part of
// the walked object too, or nil when there is none.
func (found *structures) changedByCaller(part *recursivePart, names []string) *obstacle {
	var running map[*shimast.Node]bool

	for _, list := range found.partsIndex().growths {
		if running == nil {
			running = found.runningWith(part)
		}

		if !found.isNewBefore(list, part, names) && running[found.analyzer.recursion.graph.runner(list)] &&
			!found.isMadeOnWalk(list, map[*shimast.Node]bool{}) && found.canBeGivenAsPart(list, names) {
			return &obstacle{node: list.Parent, reason: changesGivenList}
		}
	}

	return nil
}

// isNewBefore reports whether a place puts only new objects into a list, and never while the calls of a
// part run.
func (found *structures) isNewBefore(list *shimast.Node, part *recursivePart, names []string) bool {
	growth := found.growthBy(skipOuter(list))

	return growth != nil && found.putsOnlyNew(growth, names) && !found.runsInCalls(part)(growth)
}

// runners are the codes that run each code. A place of shared edges stands between the codes
// that have these edges and the codes that they run.
func (graph *callGraph) runners() map[*shimast.Node][]*shimast.Node {
	runners := map[*shimast.Node][]*shimast.Node{}

	for code, runs := range graph.runs {
		for _, run := range runs {
			runners[run.code] = append(runners[run.code], code)
		}
	}

	graph.addSharedRunners(runners)

	return runners
}

func (graph *callGraph) addSharedRunners(runners map[*shimast.Node][]*shimast.Node) {
	for code, shared := range graph.shared {
		for _, run := range shared {
			runners[run.runs.place] = append(runners[run.runs.place], code)
		}
	}

	for place, runs := range graph.places {
		for _, code := range runs.codes {
			runners[code] = append(runners[code], place)
		}
	}
}

// runningWith are the codes that can run in a call from outside that reaches a part of the
// call graph: everything behind each code that another program can run and that leads to the
// part. Both ways go over each edge once, also in a project with thousands of functions.
func (found *structures) runningWith(part *recursivePart) map[*shimast.Node]bool {
	graph := found.analyzer.recursion.graph
	if found.runners == nil {
		found.runners = graph.runners()
	}

	leading := reachedFrom(part.codes, func(code *shimast.Node) []*shimast.Node { return found.runners[code] })
	maps.DeleteFunc(leading, func(code *shimast.Node, _ bool) bool { return !found.startsOutside(code) })

	seen := map[*shimast.Node]bool{}

	return reachedFrom(slices.Collect(maps.Keys(leading)), func(code *shimast.Node) []*shimast.Node {
		return graph.newRuns(code, seen)
	})
}

// startsOutside reports whether another program can run a code. It cannot run the code of a
// module a second time.
func (found *structures) startsOutside(code *shimast.Node) bool {
	return (shimast.IsFunctionLike(code) || isClass(code)) && found.isVisible(code)
}

// reachedFrom are the codes to which steps lead from some codes, and these codes themselves.
func reachedFrom(
	codes []*shimast.Node, steps func(code *shimast.Node) []*shimast.Node,
) map[*shimast.Node]bool {
	reached := map[*shimast.Node]bool{}

	for waiting := slices.Clone(codes); len(waiting) > settings.EmptyLength; {
		code := waiting[len(waiting)-singleMember]
		waiting = waiting[:len(waiting)-singleMember]

		if !reached[code] {
			reached[code] = true
			waiting = append(waiting, steps(code)...)
		}
	}

	return reached
}

// canBeGivenAsPart reports whether a list can be the one in a field with one of some names,
// also when only another program makes it so.
func (found *structures) canBeGivenAsPart(list *shimast.Node, names []string) bool {
	analyzer := found.analyzer

	return slices.ContainsFunc(found.partsIndex().namesRead(names), func(name string) bool {
		return slices.ContainsFunc(found.partsIndex().reads[name], func(read *shimast.Node) bool {
			if read.Kind == shimast.KindBindingElement {
				read = read.Name()
			}

			return analyzer.mayHoldList(analyzer.checker.GetTypeAtLocation(read)) && found.canBeGivenAs(list, read)
		})
	})
}

// canBeGivenAs reports whether another program can make two expressions stand for one
// object: it gives one object at two ways, or gives an object of the program that it got.
// What the program alone does is followed by its names (unchangedNames, cycleIn).
func (found *structures) canBeGivenAs(one, other *shimast.Node) bool {
	first, second := found.analyzer.objectsOf(one), found.analyzer.objectsOf(other)
	if len(first) == settings.EmptyLength || len(second) == settings.EmptyLength {
		return true
	}

	return slices.ContainsFunc(first, found.isFromOutside) && slices.ContainsFunc(second, found.canComeBack) ||
		slices.ContainsFunc(first, found.canComeBack) && slices.ContainsFunc(second, found.isFromOutside)
}

// isMadeOnWalk reports whether the call from outside that runs the code around a list has
// made the list after its start: no value that a caller gave can have it as a part.
func (found *structures) isMadeOnWalk(list *shimast.Node, seen map[*shimast.Node]bool) bool {
	function := found.runningFor(outerFunction(list))
	if function == nil {
		return false
	}

	if found.analyzer.isMadeIn(list, function) {
		return !found.isGivenAway(list)
	}

	symbol := found.analyzer.namedVariable(skipOuter(list))
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Kind != shimast.KindParameter ||
		found.getsOtherValues(symbol) {
		return false
	}

	return found.getsMadeOnWalk(symbol.ValueDeclaration(), seen)
}

// runningFor is the function whose call runs a function at once: the one around it for the callback of a
// method of an array, and otherwise the function itself.
func (found *structures) runningFor(function *shimast.Node) *shimast.Node {
	for function != nil {
		given := found.callbackCall(withOuter(function).Parent)
		if given == nil || skipOuter(given.callback) != function {
			return function
		}

		function = outerFunction(function)
	}

	return nil
}

// isGivenAway reports whether another program can have a list before the place where it stands. A
// caller can then give it back as a part.
func (found *structures) isGivenAway(list *shimast.Node) bool {
	symbol := found.analyzer.variableOf(skipOuter(list))

	return found.isHeldInCall(list) && (symbol == nil || !found.leavesLater(skipOuter(list), symbol.ValueDeclaration()))
}

// getsMadeOnWalk reports whether every call of a function that no other program can call gives a
// parameter a list that isMadeOnWalk. A parameter that is asked again gets nothing else.
func (found *structures) getsMadeOnWalk(parameter *shimast.Node, seen map[*shimast.Node]bool) bool {
	if seen[parameter] {
		return true
	}

	seen[parameter] = true
	value := parameter.Initializer()

	return found.isReviver(parameter.Parent) || !found.isVisible(parameter.Parent) &&
		(value == nil || found.analyzer.isMadeIn(value, parameter.Parent)) && found.callersMake(parameter, seen)
}

// isReviver reports whether a function is the one that JSON.parse calls for each value of
// the tree that it makes.
func (found *structures) isReviver(function *shimast.Node) bool {
	call := withOuter(function).Parent

	return call.Kind == shimast.KindCallExpression && len(call.Arguments()) > settings.SecondArgument &&
		skipOuter(call.Arguments()[settings.SecondArgument]) == function && found.isParsing(call)
}

// callersMake is getsMadeOnWalk for the calls. One without the argument gives the default.
func (found *structures) callersMake(parameter *shimast.Node, seen map[*shimast.Node]bool) bool {
	return !slices.ContainsFunc(found.edges.callersOf(codeWith(parameter)), func(run codeRun) bool {
		argument := found.argumentOf(run, parameter)
		if argument.isKnown && argument.value == nil {
			return parameter.Initializer() == nil
		}

		return argument.value == nil || !run.direct || !found.isMadeOnWalk(argument.value, seen)
	})
}

// isFromOutside reports whether another program can give an object at the place where the
// search for the values (givenFlow) starts from. It starts from every parameter, also from
// the one of a function that only the program calls.
func (found *structures) isFromOutside(held *entity) bool {
	if !held.isGiven() || held.origin == nil {
		return held.isGiven()
	}

	root, isPlace := held.origin.root.(*shimast.Node)

	switch {
	case !isPlace || held.origin.isAnswer:
		return true
	case root.Kind == shimast.KindParameter:
		return found.isVisible(root.Parent)
	case held.origin.isParsed():
		return found.analyzer.givenFlow().isKeptGiven(held)
	default:
		return true
	}
}

// canComeBack reports whether a place can hold an object that another program has.
func (found *structures) canComeBack(held *entity) bool {
	return !held.isGiven() || found.isFromOutside(held)
}
