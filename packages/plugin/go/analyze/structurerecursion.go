package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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
	if slices.ContainsFunc(part.codes, leavesStack) {
		return false, nil
	}

	arcs := neededArcs(part, found.runsOf(part), found.arcsOf(part))
	if arcs == nil {
		return false, nil
	}

	var names []string
	for _, arc := range arcs {
		names = withNames(names, arc.names...)
	}

	if changed := found.unchangedNames(names); changed != nil {
		return false, changed
	}

	for _, arc := range arcs {
		if cycle := found.cycleIn(arc.from.Name(), names); cycle != nil {
			return false, cycle
		}
	}

	found.proven = append(found.proven, part)

	return true, nil
}

// leavesStack reports whether calls of a function do not stand on the stack together. Code of
// another program that changes the walked objects would then keep the calls going without
// an end, where otherwise the stack is full at some time.
func leavesStack(code *shimast.Node) bool {
	return makesGenerator(code) || isAsync(code)
}

// neededArcs leaves out the parameters without which the calls still end, such as a list
// that every call gives on: nobody has to prove anything about them. It gives nil when the
// calls do not end.
func neededArcs(part *recursivePart, runs []codeRun, arcs []partArc) []partArc {
	if !alwaysFalls(heightChanges(runs, arcs)) {
		return nil
	}

	for _, code := range part.codes {
		for _, parameter := range parametersOf(code) {
			if fewer := arcsWithout(arcs, parameter); alwaysFalls(heightChanges(runs, fewer)) {
				arcs = fewer
			}
		}
	}

	return arcs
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

	return function.Parameters()[firstParameter(function):]
}

// arcInto is what a call gives to a parameter, when it is a part of a parameter of the
// code that makes the call.
func (found *structures) arcInto(run codeRun, parameter *shimast.Node) *partArc {
	if parameter.Name().Kind != shimast.KindIdentifier ||
		parameter.AsParameterDeclaration().DotDotDotToken != nil || parameter.Initializer() != nil {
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
		passes: found.analyzer.isInlinedForEachCallback,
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
		passes: found.analyzer.isInlinedForEachCallback,
	}

	path := search.of(list)
	if path == nil || found.unchangedParts(path.names, true) != nil {
		return false
	}

	return len(path.names) > settings.EmptyLength || !found.partsIndex().grown && found.onlyReadsParameter(path.root)
}

// isOtherList reports whether a list cannot be the one that a traversal reads, because the
// types of their elements have nothing in common. A type can be wrong only behind an
// assertion, and keepsList follows a part behind every one of them.
func (found *structures) isOtherList(list, read *shimast.Node) bool {
	return found != nil && skipOuter(read).Kind == shimast.KindPropertyAccessExpression &&
		found.analyzer.holdOtherElements(list, read) && found.keepsList(read)
}

// holdOtherElements reports whether no value can be an element of both lists, by their types.
func (analyzer *Analyzer) holdOtherElements(list, read *shimast.Node) bool {
	first, second := analyzer.presentType(skipOuter(list)), analyzer.presentType(skipOuter(read))
	if first == nil || second == nil || !analyzer.isArrayLike(first) || !analyzer.isArrayLike(second) {
		return false
	}

	return !slices.ContainsFunc(analyzer.typeArguments(first), func(one *shimchecker.Type) bool {
		return slices.ContainsFunc(analyzer.typeArguments(second), func(other *shimchecker.Type) bool {
			return !isPrimitiveType(one) && !isPrimitiveType(other) ||
				analyzer.checker.IsTypeAssignableTo(one, other) || analyzer.checker.IsTypeAssignableTo(other, one)
		})
	})
}

// enlargesOthers reports whether every list that a loop enlarges is another one than the
// list that it reads.
func (found *structures) enlargesOthers(growth *growth, read *shimast.Node) bool {
	if growth.unknown || len(growth.fields) > settings.EmptyLength ||
		slices.ContainsFunc(growth.unnamed, func(list *shimast.Node) bool { return !found.isOtherList(list, read) }) {
		return false
	}

	for symbol := range growth.enlarged {
		if !found.analyzer.isOnlyHolder(symbol, growth.loop) && (symbol.ValueDeclaration() == nil ||
			!found.isOtherList(symbol.ValueDeclaration().Name(), read)) {
			return false
		}
	}

	return true
}

// onlyReadsParameter reports whether a function only reads the list that it gets.
func (found *structures) onlyReadsParameter(symbol *shimast.Symbol) bool {
	search := found.newListSearch(true)
	search.symbol(symbol.ValueDeclaration(), symbol)

	return search.run() == nil
}
