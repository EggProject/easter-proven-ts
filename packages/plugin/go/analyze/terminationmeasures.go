package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// measure is a value of a loop that can move in one direction: a number that rises
// or falls, or a text that gets shorter or longer. A chain of Float64 values that
// rises in every step ends, because there are finitely many of them, and so does
// one of lengths that falls. No smallest step is needed.
type measure struct {
	// name is the variable that holds the value.
	name string
	// strict says that the value moves in a round.
	strict smt.Term
	// weak says that it does not move back.
	weak smt.Term
}

// roundKnowledge is what may be assumed about a round of a loop.
type roundKnowledge struct {
	// known are the positions of the hypotheses.
	known []int
	// path is the path of the round, with the invariants of the loop.
	path []smt.Term
}

// hasMeasure reports whether a value of a loop is proven to move in one direction
// in every round that comes back to the start of the loop, or whether one of a pair
// does whenever the other one stays: a lexicographic order, which is a chain of
// finitely many values too. A loop that no round brings back to its start needs
// none. Only when the invariants of the loop do not prove it, further ones are
// searched.
func (prover *prover) hasMeasure(current *loop, loopNode *shimast.Node) bool {
	current = prover.withElement(prover.withConstants(current, loopNode), loopNode)
	measures := prover.measuresOf(current, loopNode)
	knowledge := prover.knowledgeOf(current, loopNode)

	if prover.moves(&knowledge, measures) || prover.holds(&knowledge, smt.BooleanLiteral(false)) {
		return true
	}

	if len(measures) == settings.EmptyLength {
		return false
	}

	start := prover.initiated(current, slices.Concat(startCandidates(current), prover.comparedCandidates(current)))
	kept := prover.keptBy(current, &knowledge, start)

	if len(kept) == settings.EmptyLength {
		return false
	}

	knowledge.path = slices.Concat(knowledge.path, candidateTerms(kept))

	return prover.moves(&knowledge, measures)
}

// moves reports whether one of the measures, or several of them in an order, are proven.
// Each one is asked for alone: a value that rises does not fall, so all of them
// together never hold.
func (prover *prover) moves(knowledge *roundKnowledge, measures []measure) bool {
	return slices.ContainsFunc(measures, func(only measure) bool { return prover.holds(knowledge, only.strict) }) ||
		prover.movesInOrder(knowledge, measures)
}

// movesInOrder reports whether measures form a lexicographic order. The first of them are all
// those that never move back. Where none of these moves, each keeps its value, and then
// another one has to move, or there is no such round. This is one level of the search of
// https://doi.org/10.1007/978-3-642-15769-1_8 and asks no question about a
// pair, so that the number of the questions grows with the number of the measures.
func (prover *prover) movesInOrder(knowledge *roundKnowledge, measures []measure) bool {
	weak := make([]candidate, settings.EmptyLength, len(measures))
	strict := make([]candidate, settings.EmptyLength, len(measures))

	for _, current := range measures {
		weak = append(weak, candidate{term: current.weak, text: current.strict.Text})
		strict = append(strict, candidate{term: current.strict, text: ""})
	}

	first := prover.holding(knowledge.known, knowledge.path, weak, nil)
	if len(first) == settings.EmptyLength {
		return false
	}

	path := slices.Clone(knowledge.path)

	for _, current := range measures {
		if slices.ContainsFunc(first, func(held candidate) bool { return held.text == current.strict.Text }) {
			path = append(path, smt.Not(current.strict))
		}
	}

	return len(prover.holding(knowledge.known, path, strict, nil)) > settings.EmptyLength
}

func (prover *prover) holds(knowledge *roundKnowledge, goal smt.Term) bool {
	asked := []candidate{{term: goal, text: ""}}

	return len(prover.holding(knowledge.known, knowledge.path, asked, nil)) > settings.EmptyLength
}

// startCandidates are predicates about the numbers of a loop that can hold in every
// round and that no condition of the library has to name: a number is an integer, is
// finite, and stays on one side of zero or of its value in front of the loop, or is the
// result of a search.
func startCandidates(current *loop) []candidate {
	var candidates []candidate

	for _, binding := range current.bindings {
		slot := current.slots[binding.value]
		if slot.state.Sort != smt.Float || slot.next.Text == slot.state.Text {
			continue
		}

		nothing := smt.Number(settings.Zero)

		for _, term := range []smt.Term{
			smt.IsInteger(slot.state), smt.IsFinite(slot.state),
			smt.Compare(settings.GreaterOrEqual, slot.state, nothing),
			smt.Compare(settings.LessOrEqual, slot.state, nothing),
			smt.Compare(settings.GreaterOrEqual, slot.state, smt.Number(noPosition)),
			smt.Compare(settings.GreaterOrEqual, slot.state, slot.initial),
			smt.Compare(settings.LessOrEqual, slot.state, slot.initial),
		} {
			candidates = append(candidates, candidate{term: term, text: ""})
		}
	}

	return candidates
}

// keptBy are the candidates that every round keeps true, by what may be assumed
// about it.
func (prover *prover) keptBy(current *loop, knowledge *roundKnowledge, candidates []candidate) []candidate {
	end := map[string]smt.Term{}
	for index := range current.slots {
		end[current.slots[index].state.Text] = current.slots[index].next
	}

	for {
		next := prover.holding(
			knowledge.known, slices.Concat(knowledge.path, candidateTerms(candidates)), candidates, end,
		)
		if len(next) == len(candidates) {
			return candidates
		}

		candidates = next
	}
}

// measuresOf are the measures of the variables that a loop changes and that no
// other code can change while it runs.
func (prover *prover) measuresOf(current *loop, loopNode *shimast.Node) []measure {
	var measures []measure

	found := prover.analyzer.growthIn(loopNode)
	overRound := prover.overRound(current)

	for index := range current.bindings {
		binding := &current.bindings[index]
		value := &current.slots[binding.value]

		if value.next.Text != value.state.Text && !prover.volatile[binding.name] &&
			!found.isAssignedElsewhere(binding.symbol) {
			measures = append(measures, prover.measuresOfVariable(current, binding, loopNode, overRound)...)
		}
	}

	doubted := prover.doubtOf(current, found)

	measures = slices.DeleteFunc(measures, func(moved measure) bool {
		return doubted.isAbout(moved.strict) || doubted.isAbout(moved.weak)
	})

	// One proven measure is enough, and z3 can need all its steps for a value that is
	// computed at length, such as the guess of a square root. A counter has a short formula.
	slices.SortStableFunc(measures, func(first, second measure) int {
		return cmp.Compare(len(smt.Symbols(first.strict)), len(smt.Symbols(second.strict)))
	})

	return measures
}

// measuresOfVariable are the directions in which one variable of a loop can move.
func (prover *prover) measuresOfVariable(
	current *loop, binding *loopBinding, loopNode *shimast.Node, overRound func(current smt.Term) smt.Term,
) []measure {
	value, absent := &current.slots[binding.value], &current.slots[binding.absent]
	state := overRound(value.state)
	next := overRound(value.next)
	present := []smt.Term{smt.Not(absent.state), smt.Not(overRound(absent.next))}

	moving := func(strict, weak smt.Term) measure {
		return measure{
			name: binding.name, strict: smt.And(append(slices.Clone(present), strict)...),
			weak: smt.And(append(slices.Clone(present), weak)...),
		}
	}

	switch state.Sort {
	case smt.Float:
		return []measure{
			moving(smt.Compare(settings.GreaterThan, next, state), smt.Compare(settings.GreaterOrEqual, next, state)),
			moving(smt.Compare(settings.LessThan, next, state), smt.Compare(settings.LessOrEqual, next, state)),
		}
	case smt.String:
		measures := []measure{moving(smt.IsShorter(next, state), smt.NotShorter(state, next))}
		if prover.isKeptShort(loopNode, binding.symbol) {
			measures = append(measures, moving(smt.IsShorter(state, next), smt.NotShorter(next, state)))
		}

		return measures
	default:
		return nil
	}
}

// isKeptShort reports whether a loop goes on only while a text is shorter than a
// limit that a length can reach. A text that gets longer in every round is no
// measure without such a limit: ECMAScript has none that ends a program.
func (prover *prover) isKeptShort(loop *shimast.Node, text *shimast.Symbol) bool {
	condition := goesOnWhile(loop)
	if condition == nil {
		return false
	}

	return slices.ContainsFunc(factsWhile(condition), func(fact shownFact) bool {
		return fact.compares() && prover.analyzer.lengthOwner(fact.left) == text &&
			prover.isReachable(prover.analyzer.growthIn(loop), fact.right, smt.LongestText)
	})
}

// isAssignedElsewhere reports whether code outside of the loop assigns a variable
// while the loop runs: a function that the loop calls, or one that code calls which
// nobody knows.
func (found *growth) isAssignedElsewhere(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(found.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		function := outerFunction(use)

		// The function around the loop can run again, with variables of its own.
		return isWriteTarget(use) && (found.isInInitializer(use) ||
			found.isSearched(function) && !isInside(found.loop, function) ||
			(found.unknown || found.foreign) && function != outerFunction(found.loop))
	})
}

// knowledgeOf is what may be assumed about a round. In a loop that makes nothing
// larger, of a program without lists of its own kind, this is everything.
// Otherwise the largest size of a value hides that the limit of the loop moves away: only
// what was known before the loop about values that do not change is left, the size of the
// lists and texts that stay as they are, and the invariants that follow from this alone.
func (prover *prover) knowledgeOf(current *loop, loopNode *shimast.Node) roundKnowledge {
	path := make([]smt.Term, settings.EmptyLength, len(current.endPath))
	overRound := prover.overRound(current)

	for _, condition := range current.endPath {
		path = append(path, overRound(condition))
	}

	found := prover.analyzer.growthIn(loopNode)
	path = conditionsWithout(path, prover.doubtOf(current, found).isAbout)

	replaced := prover.analyzer.searchListReplacements()
	if found.isNone() && replaced.changed == "" && replaced.arrays == "" {
		if found.foreign {
			return prover.checkedKnowledge(current, found, path)
		}

		return roundKnowledge{known: prover.allPositions(), path: path}
	}

	return prover.steadyKnowledge(current, found, path)
}

// conditionsWithout are the conditions of a path without those that say something about a
// value that isDoubted knows. What such a condition says beside this stays: behind
// if (item === undefined) { continue; } one condition holds both paths, and each of them
// says that index < items.length.
func conditionsWithout(path []smt.Term, isDoubted func(condition smt.Term) bool) []smt.Term {
	kept := make([]smt.Term, settings.EmptyLength, len(path))

	for _, condition := range path {
		if !isDoubted(condition) {
			kept = append(kept, condition)

			continue
		}

		kept = append(kept, slices.DeleteFunc(smt.Required(condition), isDoubted)...)
	}

	return kept
}

// steadyKnowledge is what may be assumed about a round of a loop that can make
// something larger.
func (prover *prover) steadyKnowledge(current *loop, found *growth, path []smt.Term) roundKnowledge {
	return prover.withKept(current, roundKnowledge{known: prover.steadyPositions(current, found), path: path})
}

// withKept adds the invariants of a loop that every round keeps true by what is known.
func (prover *prover) withKept(current *loop, knowledge roundKnowledge) roundKnowledge {
	knowledge.path = slices.Concat(knowledge.path, candidateTerms(prover.keptBy(current, &knowledge, current.kept)))

	return knowledge
}

// steadyPositions are the positions of the hypotheses that hold in every round
// although the loop makes something larger: those from before the loop that say
// nothing about a value that the loop reads and that can get larger, and those about
// the sizes and fields that stay as they are.
func (prover *prover) steadyPositions(current *loop, found *growth) []int {
	read := prover.constantsReadIn(current, found)
	before := prover.knownAtStart(current)

	var positions []int

	for position := range current.bodyHypotheses {
		mentioned := map[string]bool{}
		addConstants(mentioned, prover.hypotheses[position])

		if read.areSteady(mentioned) || !read.isAnyOpen(mentioned) && slices.Contains(before, position) {
			positions = append(positions, position)
		}
	}

	return positions
}

// readConstants are the constants of the values that a loop reads: the steady ones stay
// as they are while it runs, and the open ones can get larger.
type readConstants struct {
	steady map[string]bool
	open   map[string]bool
}

func (prover *prover) constantsReadIn(current *loop, found *growth) readConstants {
	constants := readConstants{steady: map[string]bool{}, open: map[string]bool{}}

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]

		kind := constants.open
		if found.isSteadyRead(read.node) {
			kind = constants.steady
		}

		for _, constant := range read.constantsOf() {
			kind[constant] = true
		}
	}

	return constants
}

// areSteady reports whether there are constants and all of them are steady.
func (constants readConstants) areSteady(mentioned map[string]bool) bool {
	for constant := range mentioned {
		if !constants.steady[constant] {
			return false
		}
	}

	return len(mentioned) > settings.EmptyLength
}

// isAnyOpen reports whether one of the constants is open and never steady.
func (constants readConstants) isAnyOpen(mentioned map[string]bool) bool {
	for constant := range mentioned {
		if constants.open[constant] && !constants.steady[constant] {
			return true
		}
	}

	return false
}
