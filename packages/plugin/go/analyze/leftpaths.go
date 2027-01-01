package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A statement can be left before its end: with break, continue, return or throw. What the
// function knew there still counts where the path goes on: behind the loop, in the catch
// block, in the finally block. The prover keeps each of these paths, and joins them where
// they meet (Barnett and Leino, Weakest-Precondition of Unstructured Programs, 2005).

// leftPath is a path that left the statements around it, or reached the end of one.
type leftPath struct {
	// target is the node after which the path of a break or a continue goes on (jumpTarget),
	// and nil for every other path.
	target *shimast.Node
	// statement is the break, continue, return or throw, or nil for the end of a statement
	// and for code that can throw.
	statement *shimast.Node
	// thrown is, for code that can throw and that the prover does not follow, whether it
	// did. It stands in the path, too.
	thrown *smt.Term
	end    pathEnd
	path   []smt.Term
	// returned are the obligations of a returned value, and borrowed those of the borrowed
	// values where the function returned.
	returned span
	borrowed span
}

// pathHere is the path that has come to the current place.
func (prover *prover) pathHere(statement *shimast.Node) leftPath {
	return leftPath{
		target: nil, statement: statement, thrown: nil, end: prover.branching(), path: prover.path,
		returned: span{start: settings.EmptyLength, end: settings.EmptyLength},
		borrowed: span{start: settings.EmptyLength, end: settings.EmptyLength},
	}
}

// endOf is the path that has come to the end of some code, or nil when none does: run runs the
// code, and reports that.
func (prover *prover) endOf(run func() bool) *leftPath {
	if run() {
		return nil
	}

	ended := prover.pathHere(nil)

	return &ended
}

// throws reports whether a path left its statements with an exception.
func (current *leftPath) throws() bool {
	return current.thrown != nil || current.statement != nil && current.statement.Kind == shimast.KindThrowStatement
}

// jump leaves the statements up to the target of a break or a continue.
func (prover *prover) jump(statement *shimast.Node) bool {
	left := prover.pathHere(statement)
	left.target = jumpTarget(statement)
	prover.leaving = append(prover.leaving, left)

	return true
}

// leave notes a return or a throw where a try statement around it can go on with it.
func (prover *prover) leave(left *leftPath) {
	if prover.guarding > settings.EmptyLength {
		prover.leaving = append(prover.leaving, *left)
	}
}

// taken are the paths noted after the first ones that a statement takes, which are
// noted no longer.
func (prover *prover) taken(first int, takes func(left *leftPath) bool) []leftPath {
	var taken []leftPath

	kept := prover.leaving[:first:first]

	for index := range prover.leaving[first:] {
		left := &prover.leaving[first+index]
		if takes(left) {
			taken = append(taken, *left)
		} else {
			kept = append(kept, *left)
		}
	}

	prover.leaving = kept

	return taken
}

// takenTo are the paths of the jumps to a target.
func (prover *prover) takenTo(target *shimast.Node, first int) []leftPath {
	return prover.taken(first, func(left *leftPath) bool { return left.target == target && target != nil })
}

// goOnAfter goes on behind a statement that jumps can leave, and reports whether no path
// does. ended is the path through the statement itself, or nil.
func (prover *prover) goOnAfter(statement *shimast.Node, base []smt.Term, first int, ended *leftPath) bool {
	ends := prover.takenTo(statement, first)
	if len(ends) == settings.EmptyLength {
		return ended == nil
	}

	if ended != nil {
		ends = append(ends, *ended)
	}

	prover.goOnWith(base, ends)

	return false
}

// goOnWith goes on where some paths meet: at least one, all behind the path base. The first
// path whose conditions hold is the one that was taken. Only the last one can have conditions
// that hold on another path, too: it is the one that goes on when the code of the others did
// not throw.
func (prover *prover) goOnWith(base []smt.Term, ends []leftPath) {
	ends = prover.withOneSort(ends)
	last := &ends[len(ends)-singleArgument]
	prover.startFrom(last.end)

	ways := make([][]smt.Term, len(ends))
	for index := range ends {
		ways[index] = ends[index].path[len(base):]
	}

	ways = inTurn(ways)

	for index := len(ends) - secondPath; index >= settings.FirstElement; index-- {
		end, here := ends[index], prover.here()
		prover.startFrom(end.end)
		prover.joinPaths(smt.And(ways[index]...), prover.here(), here)
	}

	prover.path = appendTerm(base, prover.conditionsOf(base, ends)...)
}

// secondPath is the distance of the last but one path from the number of them.
const secondPath = 2

// withOneSort puts a number, a text or a boolean nobody knows in place of a value that the
// prover does not know on one path, where another path has a known one: the value of the
// other path stays known. let result: number; has no value until a case assigns one.
func (prover *prover) withOneSort(ends []leftPath) []leftPath {
	if len(ends) == singleArgument {
		return ends
	}

	sorts, result := sortsOfDifferent(ends), slices.Clone(ends)
	symbols := slices.DeleteFunc(
		inDeclarationOrder(ends[settings.FirstElement].end.state.entries()),
		func(symbol *shimast.Symbol) bool {
			_, found := sorts[symbol]

			return !found
		},
	)

	for index := range result {
		state := result[index].end.state.copied()

		for _, symbol := range symbols {
			if state.has(symbol) {
				state.set(symbol, prover.ofSort(sorts[symbol], state.at(symbol), symbol.Name()))
			}
		}

		result[index].end.state = state
	}

	return result
}

// sortsOfDifferent are the sorts of the variables that paths have different values of, as far as
// one of them knows the value.
func sortsOfDifferent(ends []leftPath) map[*shimast.Symbol]smt.Sort {
	sorts := map[*shimast.Symbol]smt.Sort{}

	note := func(symbol *shimast.Symbol, current *value) {
		if current != nil && current.isScalar() {
			sorts[symbol] = current.term.Sort
		}
	}

	for index := range ends {
		for symbol, held := range ends[settings.FirstElement].end.state.differences(ends[index].end.state) {
			note(symbol, held.left)
			note(symbol, held.right)
		}
	}

	return sorts
}

// ofSort is a value, or an unanalysed one of a sort for a value the prover does not know.
func (prover *prover) ofSort(sort smt.Sort, current value, name string) value {
	if current.isKnown() {
		return current
	}

	unknown := prover.opaqueValue(sort, name+unknownOnOnePath)
	if current.mayBeAbsent() {
		unknown.absent = current.absent

		return unknown
	}

	absent := prover.opaqueValue(smt.Boolean, name+absentSuffix+unknownOnOnePath).term
	unknown.absent = &absent

	return unknown
}

// unknownOnOnePath says why the value of a variable is not known where paths meet.
const unknownOnOnePath = " (a value the prover does not know on one of the paths)"

// conditionsOf are the conditions, behind the path base, under which one of some paths was
// taken: none when the paths are all that there are.
func (prover *prover) conditionsOf(base []smt.Term, ends []leftPath) []smt.Term {
	ways := prover.waysTo(base, ends)
	common := ways[settings.FirstElement]

	for _, way := range ways {
		common = common[:commonLength(common, way)]
	}

	for index, way := range ways {
		ways[index] = way[len(common):]
	}

	rests := make([]smt.Term, len(ways))

	for index, way := range inTurn(ways) {
		if len(way) == settings.EmptyLength {
			return common
		}

		rests[index] = smt.And(way...)
	}

	met := smt.Or(rests...)
	prover.meetings[met.Text] = ways

	return appendTerm(common, met)
}

// inTurn are some ways without the conditions that hold because none of the ways before it was
// taken. The way to the last of many cases says of each case before it that it does not match.
func inTurn(ways [][]smt.Term) [][]smt.Term {
	shorter, before := make([][]smt.Term, len(ways)), notTaken{start: nil, known: map[string]bool{}}
	for index, way := range ways {
		shorter[index] = before.shorten(way)
	}

	return shorter
}

// notTaken is what is known behind the conditions of start because no way before was taken: these
// ways begin with the same conditions and have one more.
type notTaken struct {
	known map[string]bool
	start []smt.Term
}

func (before *notTaken) shorten(way []smt.Term) []smt.Term {
	if commonLength(before.start, way) < len(before.start) {
		before.start, before.known = nil, map[string]bool{}
	}

	start := before.start
	rest := slices.DeleteFunc(slices.Clone(way[len(start):]), func(condition smt.Term) bool {
		return before.known[condition.Text]
	})
	shorter := slices.Concat(start, rest)

	if len(before.known) == settings.EmptyLength && len(rest) > settings.EmptyLength {
		before.start, rest = way[:len(way)-singleArgument], rest[len(rest)-singleArgument:]
	}

	if len(rest) == singleArgument {
		before.known[smt.Not(rest[settings.FirstElement]).Text] = true
	}

	return shorter
}

// waysTo are the conditions of each of some paths behind the path base, or fewer ways that say
// the same.
func (prover *prover) waysTo(base []smt.Term, ends []leftPath) [][]smt.Term {
	ways, expanded := make([][]smt.Term, len(ends)), make([][]smt.Term, settings.EmptyLength, len(ends))

	for index := range ends {
		ways[index] = ends[index].path[len(base):]
	}

	if len(ends) > settings.MaximumJoinedPaths {
		return ways
	}

	for _, way := range ways {
		expanded = append(expanded, prover.expanded(way)...)
	}

	if len(expanded) <= settings.MaximumJoinedPaths {
		if fewer := withoutChoices(expanded); len(fewer) < len(expanded) {
			return fewer
		}
	}

	return ways
}

// expanded are the ways that a path stands for: where paths met on it, each of them.
func (prover *prover) expanded(path []smt.Term) [][]smt.Term {
	ways := [][]smt.Term{make([]smt.Term, settings.EmptyLength, len(path))}

	for _, condition := range path {
		if met, found := prover.meetings[condition.Text]; found && len(ways)*len(met) <= settings.MaximumJoinedPaths {
			ways = continued(ways, met)

			continue
		}

		// Every way is a list of its own, so nothing else gets the condition.
		for index := range ways {
			ways[index] = append(ways[index], condition)
		}
	}

	return ways
}

// continued is every way with every one of some others behind it.
func continued(ways, others [][]smt.Term) [][]smt.Term {
	longer := make([][]smt.Term, settings.EmptyLength, len(ways)*len(others))

	for _, way := range ways {
		for _, more := range others {
			longer = append(longer, appendTerm(way, more...))
		}
	}

	return longer
}

// withoutChoices joins two ways that differ only in the last condition, which holds on one
// and not on the other, until there are none, and leaves out a way that only adds
// conditions to another one.
func withoutChoices(ways [][]smt.Term) [][]smt.Term {
	for {
		fewer := joinedOnce(ways)
		if len(fewer) == len(ways) {
			return ways
		}

		ways = fewer
	}
}

func joinedOnce(ways [][]smt.Term) [][]smt.Term {
	for first := range ways {
		for second := first + singleArgument; second < len(ways); second++ {
			if joined, found := joinedWay(ways[first], ways[second]); found {
				fewer := slices.Clone(ways)
				fewer[first] = joined

				return slices.Delete(fewer, second, second+singleArgument)
			}
		}
	}

	return ways
}

// joinedWay is the way that two ways are together, or false when it has to be two.
func joinedWay(first, second []smt.Term) ([]smt.Term, bool) {
	shared := commonLength(first, second)

	switch {
	case shared == len(first):
		return first, true
	case shared == len(second):
		return second, true
	case shared == len(first)-singleArgument && shared == len(second)-singleArgument &&
		areOpposite(first[shared], second[shared]):
		return first[:shared], true
	default:
		return nil, false
	}
}

// areOpposite reports whether one of two conditions is written as the negation of the other.
func areOpposite(first, second smt.Term) bool {
	return smt.Not(first).Text == second.Text || smt.Not(second).Text == first.Text
}

// commonLength is the number of conditions with which two paths begin alike.
func commonLength(first, second []smt.Term) int {
	length := settings.EmptyLength
	for length < min(len(first), len(second)) && first[length].Text == second[length].Text {
		length++
	}

	return length
}
