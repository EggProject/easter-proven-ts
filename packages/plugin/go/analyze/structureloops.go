package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// loopStructure is a loop that walks a structure. The program does not change the objects
// during the walk, but other programs can: the emitted code counts the objects in front of
// the loop, and stops it when it has more rounds.
type loopStructure struct {
	// value names the variable that is counted.
	value *shimast.Node
	// missing is what keeps the loop from being proven to end, when only this is missing.
	missing *obstacle
	// taken is the element that a round takes from a walked list, or nil.
	taken *takenElement
	// visited is what a walk with a Set of the visited values counts, or nil for every other loop.
	visited *visitedLoop
	names   []string
	// repeats is how often a round can put the same part into the walked list, or 0 when the
	// walked variable is no list.
	repeats int
	isEnded bool
}

// ofLoop decides whether a loop ends because it walks a structure: a variable gets a part
// of its own value in every round, or a list gives away an element in every round and
// gets only parts of it. A walk that notes in a Set what it has visited ends on every graph.
func (found *structures) ofLoop(loop *shimast.Node) loopStructure {
	if known, isKnown := found.loops[loop]; isKnown {
		return known
	}

	judged := loopStructure{
		value: nil, names: nil, missing: nil, taken: nil, isEnded: false, repeats: settings.EmptyLength,
		visited: nil,
	}

	if isLoop(loop) && loop.Kind != shimast.KindForInStatement {
		judged.visited = found.endsVisited(loop)
		judged.isEnded = judged.visited != nil
	}

	if !judged.isEnded && isLoop(loop) && loop.Kind != shimast.KindForInStatement {
		if walked := found.walkIn(loop); walked != nil {
			judged = found.judgeWalk(loop, walked)
		}
	}

	found.loops[loop] = judged

	return judged
}

// walkIn finds the walk of a loop, or nil.
func (found *structures) walkIn(loop *shimast.Node) *loopWalk {
	if loop.Kind == shimast.KindForOfStatement {
		return found.walkedList(loop)
	}

	for _, find := range []func(*shimast.Node) *loopWalk{found.walkedVariable, found.walkedList} {
		if walked := find(loop); walked != nil {
			return walked
		}
	}

	return nil
}

// loopWalk is a variable whose value, or whose elements, get lower in every round.
type loopWalk struct {
	variable *shimast.Node
	// taken is the element that a round takes from a list, or nil.
	taken *takenElement
	names []string
	// repeats is as in loopStructure.
	repeats int
}

func (found *structures) judgeWalk(loop *shimast.Node, walked *loopWalk) loopStructure {
	judged := loopStructure{
		value: walked.variable, names: walked.names, isEnded: false,
		missing: found.unchangedBut(loop, walked.names, found.runsInLoop(loop)),
		repeats: walked.repeats, taken: walked.taken, visited: nil,
	}

	if judged.missing == nil && walked.repeats > settings.EmptyLength {
		judged.missing = found.filledElsewhere(loop, walked.variable)
	}

	if judged.missing == nil && walked.repeats > settings.EmptyLength {
		judged.missing = found.movedElsewhere(loop, walked)
	}

	if judged.missing == nil {
		judged.missing = found.cycleIn(walked.variable, walked.names, true)
	}

	judged.isEnded = judged.missing == nil

	return judged
}

const fillsWalkedList = "can put something into the list that the loop walks"

// filledElsewhere is the first place outside of a loop that can make its list longer while the loop
// runs, under any name, or nil when there is none. The places in the loop that name the variable are
// judged as parts of the round (keepsWalk).
func (found *structures) filledElsewhere(loop, list *shimast.Node) *obstacle {
	symbol := found.analyzer.valueSymbol(list)
	if found.isMadeFor(symbol, loop) {
		return nil
	}

	for _, grown := range found.partsIndex().grown {
		if found.runsUnseen(grown, loop, symbol) && found.analyzer.canMeet(grown, list) {
			return &obstacle{node: grown.Parent, reason: fillsWalkedList}
		}
	}

	return nil
}

// runsUnseen reports whether a place that makes a list longer can run with a loop, and is none that
// is judged as a part of the round.
func (found *structures) runsUnseen(grown, loop *shimast.Node, list *shimast.Symbol) bool {
	if isInside(grown, loop) {
		return found.analyzer.variableOf(skipOuter(grown)) != list
	}

	return found.runsAgain(grown, loop)
}

// isMadeFor reports whether each call of the function around a loop makes the list of a variable anew.
func (found *structures) isMadeFor(symbol *shimast.Symbol, loop *shimast.Node) bool {
	value := symbol.ValueDeclaration().Initializer()

	return value != nil && found.analyzer.makesValue(value) && isOwnVariable(symbol, loop)
}

// isOwnVariable reports whether each call of the function around a loop has a variable of its own. One
// from outside of the function is the same for a call that the loop starts.
func isOwnVariable(symbol *shimast.Symbol, loop *shimast.Node) bool {
	return outerFunction(symbol.ValueDeclaration()) == outerFunction(loop)
}

// isApart reports whether a place writes the variable of a loop only in its rounds, or never while the
// loop runs.
func (found *structures) isApart(symbol *shimast.Symbol, place, loop *shimast.Node) bool {
	return outerFunction(place) == outerFunction(loop) &&
		(runsInRounds(place, loop) || isOwnVariable(symbol, loop) || !found.runsAgain(place, loop))
}

// runsAgain reports whether a loop can run the function around a place outside of it.
func (found *structures) runsAgain(place, loop *shimast.Node) bool {
	running := found.analyzer.growthIn(loop)

	return running.unknown || running.runs(place)
}

// walkedVariable finds a variable that gets a lower part of its value in every round.
func (found *structures) walkedVariable(loop *shimast.Node) *loopWalk {
	tried := map[*shimast.Symbol]bool{}

	var walked *loopWalk

	hasPart(loop, func(part *shimast.Node) bool {
		target := writtenVariable(part)
		if target == nil {
			return false
		}

		symbol := found.analyzer.valueSymbol(target)
		if symbol == nil || tried[symbol] {
			return false
		}

		tried[symbol] = true
		walked = found.walkOf(loop, target, symbol)

		return walked != nil
	})

	return walked
}

// writtenVariable is the variable that a plain assignment writes, or nil.
func writtenVariable(node *shimast.Node) *shimast.Node {
	if node.Kind != shimast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
		return nil
	}

	target := skipOuter(node.AsBinaryExpression().Left)
	if target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
}

// walkOf judges the assignments of a variable in a loop. With more than one of them a
// constant can hold a part of an earlier value, so only parts of the variable itself count.
func (found *structures) walkOf(loop, target *shimast.Node, symbol *shimast.Symbol) *loopWalk {
	assignments := found.assignmentsIn(loop, symbol)
	if len(assignments) == settings.EmptyLength || !found.analyzer.everyRound(loop, func(node *shimast.Node) bool {
		written := writtenVariable(node)

		return written != nil && found.analyzer.valueSymbol(written) == symbol
	}) {
		return nil
	}

	names := found.stepsDown(loop, assignments, symbol)
	if names == nil {
		return nil
	}

	return &loopWalk{variable: target, taken: nil, names: names, repeats: settings.EmptyLength}
}

// stepsDown are the fields over which every assignment gives a variable a lower part of its
// own value, or nil when one does not.
func (found *structures) stepsDown(loop *shimast.Node, assignments []*shimast.Node, symbol *shimast.Symbol) []string {
	search := &stepSearch{
		found: found, home: loop.Statement(), isRoot: func(other *shimast.Symbol) bool { return other == symbol },
		passes: func(*shimast.Node) bool { return false }, isInBranch: false,
		isInList: false, isSpread: false, followed: nil,
		isFilled: len(assignments) == singleArgument && found.asksForElement(loop, symbol),
	}

	var names []string

	for _, assignment := range assignments {
		if len(assignments) > singleArgument {
			search.home = assignment
		}

		path := search.of(assignment.AsBinaryExpression().Right)
		if path == nil || !path.isLower {
			return nil
		}

		names = withNames(names, path.names...)
	}

	return names
}

// runsInRounds reports whether a place stands in a loop, and not in the part of a for loop that runs
// once.
func runsInRounds(place, loop *shimast.Node) bool {
	return isInside(place, loop) && (loop.Kind != shimast.KindForStatement ||
		loop.AsForStatement().Initializer == nil || !isInside(place, loop.AsForStatement().Initializer))
}

// asksForElement reports whether a loop asks in front of each round whether a list has an element.
func (found *structures) asksForElement(loop *shimast.Node, list *shimast.Symbol) bool {
	condition := goesOnWhile(loop)

	return condition != nil && loop.Kind != shimast.KindDoStatement &&
		slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool {
			named := filledList(part)

			return named != nil && found.analyzer.valueSymbol(named) == list
		})
}

// assignmentsIn are the assignments of a variable in a loop, or nothing when something else
// than a plain assignment in the same function can write the variable.
func (found *structures) assignmentsIn(loop *shimast.Node, symbol *shimast.Symbol) []*shimast.Node {
	if symbol.ValueDeclaration() == nil || isInside(symbol.ValueDeclaration(), loop.Statement()) {
		return nil
	}

	var assignments []*shimast.Node

	isPlain := found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		if !isWriteTarget(mention) || mention.Parent.Name() == mention {
			return true
		}

		assignment := withOuter(mention).Parent
		assignments = append(assignments, assignment)

		return writtenVariable(assignment) == mention && found.isApart(symbol, mention, loop)
	})
	if !isPlain {
		return nil
	}

	return slices.DeleteFunc(assignments, func(assignment *shimast.Node) bool {
		return !runsInRounds(assignment, loop)
	})
}
