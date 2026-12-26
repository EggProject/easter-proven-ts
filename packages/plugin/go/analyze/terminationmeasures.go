package analyze

import (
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
// finitely many values too. Only when the invariants of the loop do not prove it,
// further ones are searched.
func (prover *prover) hasMeasure(current *loop, loopNode *shimast.Node) bool {
	measures := prover.measuresOf(current, loopNode)
	if len(measures) == settings.EmptyLength {
		return false
	}

	knowledge := prover.knowledgeOf(current, loopNode)
	if prover.moves(&knowledge, measures) {
		return true
	}

	start := prover.initiated(current, startCandidates(current))
	kept := prover.keptBy(current, &knowledge, start)

	if len(kept) == settings.EmptyLength {
		return false
	}

	knowledge.path = slices.Concat(knowledge.path, candidateTerms(kept))

	return prover.moves(&knowledge, measures)
}

// moves reports whether one of the measures, or a pair of them, is proven.
func (prover *prover) moves(knowledge *roundKnowledge, measures []measure) bool {
	strict := make([]candidate, settings.EmptyLength, len(measures))
	for _, moved := range measures {
		strict = append(strict, candidate{term: moved.strict, text: ""})
	}

	if prover.anyHolds(knowledge, strict) {
		return true
	}

	pairs := pairsOf(measures)

	return len(measures) <= settings.MaximumPairedMeasures && len(pairs) > settings.EmptyLength &&
		prover.anyHolds(knowledge, pairs)
}

// startCandidates are predicates about the numbers of a loop that can hold in every
// round and that no condition of the library has to name: a number is an integer, is
// finite, and stays on one side of zero or of its value in front of the loop.
func startCandidates(current *loop) []candidate {
	var candidates []candidate

	for _, binding := range current.bindings {
		slot := current.slots[binding.value]
		if slot.state.Sort != smt.Float || slot.next.Text == slot.state.Text {
			continue
		}

		zero := smt.Number(settings.Zero)

		for _, term := range []smt.Term{
			smt.IsInteger(slot.state), smt.IsFinite(slot.state),
			smt.Compare(settings.GreaterOrEqual, slot.state, zero), smt.Compare(settings.LessOrEqual, slot.state, zero),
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

func (prover *prover) anyHolds(knowledge *roundKnowledge, candidates []candidate) bool {
	return len(prover.holding(knowledge.known, knowledge.path, candidates, nil)) > settings.EmptyLength
}

// pairsOf are the lexicographic orders of two measures: the first moves, or it does
// not move back and the second moves.
func pairsOf(measures []measure) []candidate {
	var pairs []candidate

	for first := range measures {
		for second := range measures {
			if first != second {
				pairs = append(pairs, candidate{text: "", term: smt.Or(
					measures[first].strict, smt.And(measures[first].weak, measures[second].strict),
				)})
			}
		}
	}

	return pairs
}

// measuresOf are the measures of the variables that a loop changes and that no
// other code can change while it runs.
func (prover *prover) measuresOf(current *loop, loopNode *shimast.Node) []measure {
	var measures []measure

	found := prover.analyzer.growthIn(loopNode)

	for _, binding := range current.bindings {
		value, absent := current.slots[binding.value], current.slots[binding.absent]
		if value.next.Text == value.state.Text || prover.volatile[binding.name] || found.isAssignedElsewhere(binding.symbol) {
			continue
		}

		state := prover.overState(value.state, current)
		next := prover.overState(value.next, current)
		present := []smt.Term{smt.Not(absent.state), smt.Not(prover.overState(absent.next, current))}

		switch state.Sort {
		case smt.Float:
			for _, direction := range []struct{ strict, weak string }{
				{strict: settings.GreaterThan, weak: settings.GreaterOrEqual},
				{strict: settings.LessThan, weak: settings.LessOrEqual},
			} {
				measures = append(measures, measure{
					strict: smt.And(append(slices.Clone(present), smt.Compare(direction.strict, next, state))...),
					weak:   smt.And(append(slices.Clone(present), smt.Compare(direction.weak, next, state))...),
				})
			}
		case smt.String:
			measures = append(measures,
				measure{
					strict: smt.And(append(slices.Clone(present), smt.IsShorter(next, state))...),
					weak:   smt.And(append(slices.Clone(present), smt.NotShorter(state, next))...),
				},
				measure{
					strict: smt.And(append(slices.Clone(present), smt.IsShorter(state, next),
						smt.LengthAtMost(next, settings.LongestMeasuredText))...),
					weak: smt.And(append(slices.Clone(present), smt.NotShorter(next, state))...),
				},
			)
		case smt.Boolean:
		default:
		}
	}

	return measures
}

// isAssignedElsewhere reports whether code outside of the loop assigns a variable
// while the loop runs: a function that the loop calls, or one that code calls which
// nobody knows.
func (found *growth) isAssignedElsewhere(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(found.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		function := functionAround(use)

		return isWriteTarget(use) && (found.functions[function] && !isInside(found.loop, function) ||
			found.unknown && function != functionAround(found.loop))
	})
}

// knowledgeOf is what may be assumed about a round. In a loop that makes nothing
// larger this is everything. Otherwise the largest size of a value hides that the
// limit of the loop moves away: only what was known before the loop about values
// that do not change is left, the size of the lists and texts that stay as they
// are, and the invariants that follow from this alone.
func (prover *prover) knowledgeOf(current *loop, loopNode *shimast.Node) roundKnowledge {
	path := make([]smt.Term, settings.EmptyLength, len(current.endPath))
	for _, condition := range current.endPath {
		path = append(path, prover.overState(condition, current))
	}

	found := prover.analyzer.growthIn(loopNode)
	if found.isNone() {
		return roundKnowledge{known: prover.allPositions(), path: path}
	}

	knowledge := roundKnowledge{known: prover.steadyPositions(current, found), path: path}
	knowledge.path = slices.Concat(path, candidateTerms(prover.keptBy(current, &knowledge, current.kept)))

	return knowledge
}

// steadyPositions are the positions of the hypotheses that hold in every round
// although the loop makes something larger: those from before the loop that say
// nothing about a value that the loop reads and that can get larger, and those about
// the sizes and fields that stay as they are.
func (prover *prover) steadyPositions(current *loop, found *growth) []int {
	open, steady := map[string]bool{}, map[string]bool{}

	for index := range prover.reads[current.reads.start:current.reads.end] {
		read := &prover.reads[current.reads.start+index]
		constants := open

		if found.isSteadyRead(read.node) {
			constants = steady
		}

		for _, constant := range read.constantsOf() {
			constants[constant] = true
		}
	}

	var positions []int

	before := prover.knownAtStart(current)
	for position := range current.bodyHypotheses {
		mentioned := map[string]bool{}
		addConstants(mentioned, prover.hypotheses[position])

		isSteady, isOpen := len(mentioned) > settings.EmptyLength, false
		for constant := range mentioned {
			isSteady = isSteady && steady[constant]
			isOpen = isOpen || open[constant] && !steady[constant]
		}

		if isSteady || !isOpen && slices.Contains(before, position) {
			positions = append(positions, position)
		}
	}

	return positions
}

// isSteadyRead reports whether a field or an element that a loop reads has the same
// value in every round, or is the length of a list or a text that gets no larger.
func (found *growth) isSteadyRead(node *shimast.Node) bool {
	if node == nil || !isMemberRead(node) {
		return false
	}

	if node.Kind == shimast.KindPropertyAccessExpression && node.Name().Text() == lengthProperty {
		return found.keepsSize(node.Expression())
	}

	return found.keepsPath(node)
}
