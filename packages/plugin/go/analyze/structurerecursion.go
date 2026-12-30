package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// partArc says that a call gives a part of a parameter to a parameter.
type partArc struct {
	run codeRun
	// from and into are the parameters.
	from, into *shimast.Node
	names      []string
	isLower    bool
}

// provesPart proves that the calls of a part of the call graph end because they walk down
// a structure: over every endless chain of the calls the height of a value would fall for
// ever. It gives the place that keeps the proof from being made when only this is missing.
func (found *structures) provesPart(part *recursivePart) (bool, *obstacle) {
	if part.leavesStack() {
		return false, nil
	}

	if found.recursionEndsVisited(part) {
		return true, nil
	}

	arcs := found.neededArcs(part, found.runsOf(part), found.arcsOf(part))
	if arcs == nil {
		return false, nil
	}

	var names []string
	for _, arc := range arcs {
		names = withNames(names, arc.names...)
	}

	missing := found.changedOnWalk(part, names)
	for index := settings.FirstElement; missing == nil && index < len(arcs); index++ {
		missing = found.cycleInParameter(arcs[index].from, names)
	}

	if missing == nil {
		found.proven = append(found.proven, part)
	}

	return missing == nil, missing
}

// cycleInParameter is cycleIn for a parameter of a walk. A function reaches the object that a pattern
// takes apart only through the names of the pattern.
func (found *structures) cycleInParameter(parameter *shimast.Node, names []string) *obstacle {
	if parameter.Name().Kind == shimast.KindIdentifier {
		return found.cycleIn(parameter.Name(), names, false)
	}

	isHanded := slices.ContainsFunc(namesBound(parameter.Name()), func(name *shimast.Node) bool {
		return found.isHandedBefore(name, parameter)
	})
	if isHanded && found.canBeWritten(found.analyzer.checker.GetTypeAtLocation(parameter), names) {
		return &obstacle{node: parameter, reason: changedOutside}
	}

	return found.cycleIn(parameter, names, false)
}

// leavesStack reports whether calls of a function do not stand on the stack together. Code of
// another program that changes the walked objects would then keep the calls going without
// an end, where otherwise the stack is full at some time.
func leavesStack(code *shimast.Node) bool {
	return makesGenerator(code) || isAsync(code)
}

// leavesStack reports whether the calls of a part do not stand on the stack together. A
// generator that is read where it is made, as in yield* visit(child), does: each step of the
// outer one runs the step of the inner one, so the chain of the generators that are not
// finished is on the stack in every step, and code of another program that makes the walk go
// on for ever fills the stack
// (https://tc39.es/ecma262/#sec-generator-function-definitions-runtime-semantics-evaluation).
func (part *recursivePart) leavesStack() bool {
	return slices.ContainsFunc(part.codes, isAsync) || slices.ContainsFunc(part.runs, func(run codeRun) bool {
		return makesGenerator(run.code) && !isReadAtOnce(run.site)
	})
}

// isReadAtOnce reports whether a loop, a spread or a yield* reads the generator that a call
// makes right where it is made.
func isReadAtOnce(call *shimast.Node) bool {
	reader := withOuter(call).Parent

	return reader != nil && (reader.Kind == shimast.KindForOfStatement || reader.Kind == shimast.KindSpreadElement ||
		reader.Kind == shimast.KindYieldExpression) &&
		slices.ContainsFunc(startedIterables(reader), func(iterable *shimast.Node) bool {
			return skipOuter(iterable) == skipOuter(call)
		})
}

// neededArcs leaves out the parameters without which the calls still end, such as a list
// that every call gives on: nobody has to prove anything about them. It gives nil when the
// calls do not end.
func (found *structures) neededArcs(part *recursivePart, runs []codeRun, arcs []partArc) []partArc {
	if !found.heightsFall(runs, arcs) {
		return nil
	}

	for _, code := range part.codes {
		for _, parameter := range parametersOf(code) {
			if fewer := arcsWithout(arcs, parameter); found.heightsFall(runs, fewer) {
				arcs = fewer
			}
		}
	}

	return arcs
}

// heightsFall reports whether the heights of the parameters, with what the calls do once, end the calls.
func (found *structures) heightsFall(runs []codeRun, arcs []partArc) bool {
	return alwaysFalls(heightChanges(runs, arcs)) ||
		found.endsByStates(runs, func() []*sizeChange { return heightChanges(runs, arcs) })
}

// arcsWithout leaves out what a parameter gets and gives.
func arcsWithout(arcs []partArc, parameter *shimast.Node) []partArc {
	return slices.DeleteFunc(slices.Clone(arcs), func(arc partArc) bool {
		return arc.from == parameter || arc.into == parameter
	})
}

// heightChanges are the size changes of the calls, with the heights of the parameters as
// sizes.
func heightChanges(runs []codeRun, arcs []partArc) []*sizeChange {
	changes := make([]*sizeChange, settings.EmptyLength, len(runs))

	for _, run := range runs {
		change := &sizeChange{from: run.from, into: run.code, arcs: map[changeArc]bool{}}

		for _, arc := range arcs {
			if arc.run == run {
				change.arcs[changeArc{from: positionOf(arc.from), into: positionOf(arc.into)}] = arc.isLower
			}
		}

		changes = append(changes, change)
	}

	return changes
}

func positionOf(parameter *shimast.Node) int {
	return slices.Index(parameter.Parent.Parameters(), parameter)
}

// arcsOf finds the parts of parameters that the calls of a part give on.
func (found *structures) arcsOf(part *recursivePart) []partArc {
	var arcs []partArc

	for _, run := range found.runsOf(part) {
		for _, parameter := range parametersOf(run.code) {
			if arc := found.arcInto(run, parameter); arc != nil {
				arcs = append(arcs, *arc)
			}
		}
	}

	return arcs
}

// parametersOf are the parameters of a function or of the constructor of a class.
func parametersOf(code *shimast.Node) []*shimast.Node {
	function := code
	if isClass(code) {
		function = constructorOf(code)
	}

	if function == nil || !shimast.IsFunctionLike(function) {
		return nil
	}

	return function.Parameters()[leadingThisParameters(function):]
}

// arcInto is what a call gives to a parameter, when it is a part of a parameter of the
// code that makes the call.
func (found *structures) arcInto(run codeRun, parameter *shimast.Node) *partArc {
	if parameter.AsParameterDeclaration().DotDotDotToken != nil || parameter.Initializer() != nil {
		return nil
	}

	argument := found.argumentOf(run, parameter)
	if argument.value == nil {
		return nil
	}

	own := parametersOf(run.from)
	search := &stepSearch{
		found: found, home: nil,
		isRoot: func(symbol *shimast.Symbol) bool {
			return slices.Contains(own, symbol.ValueDeclaration()) && !found.getsOtherValues(symbol)
		},
		// A callback that the call graph does not count as a code runs inside of its function.
		passes: found.analyzer.isInlinedForEachCallback, isFilled: false, isInBranch: false,
		isInList: false, isSpread: false, followed: nil,
	}

	path := search.of(argument.value)
	if path == nil {
		return nil
	}

	return &partArc{
		run: run, from: path.root.ValueDeclaration(), into: parameter, names: path.names, isLower: path.isLower,
	}
}

// keepsList reports whether the program puts nothing into a list that a traversal reads
// when the function around it calls itself: the list is a part that nothing changes, or a
// parameter that is only read. Nothing is known about a list before the call graph is there.
func (found *structures) keepsList(list *shimast.Node) bool {
	if found == nil {
		return false
	}

	search := &stepSearch{
		found: found, home: nil,
		isRoot: func(symbol *shimast.Symbol) bool {
			return symbol.ValueDeclaration().Kind == shimast.KindParameter && !found.getsOtherValues(symbol) &&
				!found.analyzer.isInlinedForEachCallback(symbol.ValueDeclaration().Parent)
		},
		passes: found.analyzer.isInlinedForEachCallback, isFilled: false, isInBranch: false,
		isInList: false, isSpread: false, followed: nil,
	}

	path := search.of(list)
	if path == nil || found.unchangedParts(path.names, true) != nil {
		return false
	}

	return len(path.names) > settings.EmptyLength || !found.growsElsewhere(list) && found.onlyReadsParameter(path.root)
}

// growsElsewhere reports whether a list that the program enlarges in a field, in an element
// or behind a call can be another list. When only another program makes them one, the count
// in the traversal stops it.
func (found *structures) growsElsewhere(list *shimast.Node) bool {
	return slices.ContainsFunc(found.partsIndex().grown, func(grown *shimast.Node) bool {
		return skipOuter(grown).Kind != shimast.KindIdentifier && found.analyzer.canMeet(grown, list)
	})
}

// onlyReadsParameter reports whether a function only reads the list that it gets.
func (found *structures) onlyReadsParameter(symbol *shimast.Symbol) bool {
	search := found.newListSearch(true)
	search.symbol(symbol.ValueDeclaration(), symbol)

	return search.run() == nil
}
