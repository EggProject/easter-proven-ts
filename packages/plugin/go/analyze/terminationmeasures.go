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
	current = prover.withElement(current, loopNode)
	measures := prover.measuresOf(current, loopNode)
	knowledge := prover.knowledgeOf(current, loopNode)
	knowledge.known = prover.withoutPlaces(knowledge.known)

	if prover.movesByRanges(current, knowledge, measures) || prover.movesByPlaces(current, knowledge, measures) {
		return true
	}

	return prover.moves(&knowledge, measures) || prover.movesByInvariants(current, knowledge, measures) ||
		prover.movesBySteps(current, knowledge, measures) || prover.hasOneRound(current, knowledge)
}

// movesByInvariants is hasMeasure with the further invariants.
func (prover *prover) movesByInvariants(current *loop, knowledge roundKnowledge, measures []measure) bool {
	if len(measures) == settings.EmptyLength {
		return false
	}

	start := prover.initiated(current, slices.Concat(
		startCandidates(current), prover.comparedCandidates(current), prover.equalityCandidates(current),
	))
	kept := prover.keptBy(current, &knowledge, start)

	if len(kept) == settings.EmptyLength {
		return false
	}

	knowledge.path = slices.Concat(knowledge.path, candidateTerms(kept))

	return prover.moves(&knowledge, measures)
}

// hasOneRound reports whether no round follows another one, because what is known excludes the path of
// a round that comes back to the start of the loop with values for which the loop goes on. Only what
// the path is about is asked for.
func (prover *prover) hasOneRound(current *loop, knowledge roundKnowledge) bool {
	knowledge.path = slices.Concat(knowledge.path, prover.goesOnForCertain(current))
	stated := prover.hypothesesAt(knowledge.known, nil)
	connected := connectedConstants(knowledge.path, stated)

	known := slices.DeleteFunc(slices.Clone(knowledge.known), func(position int) bool {
		return !isConnected(prover.hypotheses[position], connected)
	})

	return prover.follows(known, knowledge.path, smt.BooleanLiteral(false))
}

// movesByRanges is hasMeasure by the ranges of the numbers alone, with the further invariants.
func (prover *prover) movesByRanges(current *loop, knowledge roundKnowledge, measures []measure) bool {
	if len(measures) == settings.EmptyLength || prover.asksRanges {
		return false
	}

	prover.asksRanges = true
	defer func() { prover.asksRanges = false }()

	knowledge.path = slices.Concat(knowledge.path, prover.goesOnForCertain(current))

	kept := prover.keptBy(current, &knowledge, prover.initiated(current, prover.rangeCandidates(current)))
	knowledge.path = slices.Concat(knowledge.path, candidateTerms(kept))

	return prover.moves(&knowledge, measures)
}

// movesByPlaces is movesByRanges with what is known about the places that searches of the rounds
// find. The text or the list that is searched gets no larger.
func (prover *prover) movesByPlaces(current *loop, knowledge roundKnowledge, measures []measure) bool {
	if current.node == nil || len(prover.noted.places) == settings.EmptyLength {
		return false
	}

	places := prover.steadyPlaces(current)
	knowledge.known = slices.Concat(knowledge.known, places)

	if len(places) == settings.EmptyLength || !prover.movesByRanges(current, knowledge, measures) {
		return false
	}

	for _, position := range places {
		prover.analyzer.guardPlace(current.node, prover.noted.places[position])
	}

	return true
}

// steadyPlaces are the positions of the hypotheses about the places that searches of the rounds find
// in something that gets no larger.
func (prover *prover) steadyPlaces(current *loop) []int {
	found := prover.analyzer.growthIn(current.node)

	return slices.DeleteFunc(positionsBefore(current.bodyHypotheses), func(position int) bool {
		searched := prover.noted.places[position]

		return searched == nil || !isInside(searched, current.node) || !found.keepsSize(searched)
	})
}

// guardPlace makes the emitted code check that a text is one, or that a search in a list goes on
// behind its start.
func (analyzer *Analyzer) guardPlace(loop, searched *shimast.Node) {
	if analyzer.isPrimitive(searched) {
		analyzer.guardType(searched, isText)

		return
	}

	if analyzer.guards.places[loop] == nil {
		analyzer.guards.places[loop] = map[*shimast.Node]bool{}
	}

	analyzer.guards.places[loop][callOf(withOuter(searched).Parent)] = true
}

// moves reports whether one of the measures, or several of them in an order, are proven.
// Each one is asked for alone: a value that rises does not fall, so all of them
// together never hold.
func (prover *prover) moves(knowledge *roundKnowledge, measures []measure) bool {
	prover.asksMeasures = !prover.asksRanges
	defer func() { prover.asksMeasures = false }()

	return slices.ContainsFunc(measures, func(only measure) bool { return prover.holds(knowledge, only.strict) }) ||
		prover.movesInOrder(knowledge, measures)
}

// movesInOrder reports whether measures form a lexicographic order. The first of them are all
// those that never move back. Where none of these moves, each keeps its value, and then
// another one has to move, or there is no such round. This is one level of the search of
// https://doi.org/10.1007/978-3-642-15769-1_8 and asks no question about a
// pair, so that the number of the questions grows with the number of the measures. The ranges
// of the numbers are asked for every level: hours, minutes and seconds have three.
func (prover *prover) movesInOrder(knowledge *roundKnowledge, measures []measure) bool {
	level := roundKnowledge{known: knowledge.known, path: slices.Clone(knowledge.path)}

	for len(measures) > settings.EmptyLength {
		isMoving := prover.neverBack(&level, measures)
		moving := slices.DeleteFunc(slices.Clone(measures), func(current measure) bool { return !isMoving(current) })

		if len(moving) == settings.EmptyLength || prover.oneMoves(&level, moving) {
			return len(moving) > settings.EmptyLength
		}

		level.path = slices.Concat(level.path, unmoved(moving))

		if !prover.asksRanges {
			return prover.anyMoves(&level, measures)
		}

		measures = slices.DeleteFunc(slices.Clone(measures), isMoving)
	}

	return false
}

// neverBack tells which of the measures never move back.
func (prover *prover) neverBack(knowledge *roundKnowledge, measures []measure) func(current measure) bool {
	weak := make([]candidate, settings.EmptyLength, len(measures))
	for index := range measures {
		weak = append(weak, candidate{term: measures[index].weak, text: measures[index].strict.Text})
	}

	held := map[string]bool{}
	for _, never := range prover.holding(knowledge.known, knowledge.path, weak, nil) {
		held[never.text] = true
	}

	return func(current measure) bool { return held[current.strict.Text] }
}

// unmoved says that none of the measures moves.
func unmoved(measures []measure) []smt.Term {
	conditions := make([]smt.Term, settings.EmptyLength, len(measures))
	for index := range measures {
		conditions = append(conditions, smt.Not(measures[index].strict))
	}

	return conditions
}

func (prover *prover) anyMoves(knowledge *roundKnowledge, measures []measure) bool {
	strict := make([]candidate, settings.EmptyLength, len(measures))
	for index := range measures {
		strict = append(strict, candidate{term: measures[index].strict, text: ""})
	}

	return len(prover.holding(knowledge.known, knowledge.path, strict, nil)) > settings.EmptyLength
}

// oneMoves reports whether one of the measures that never move back moves in every round, which
// the ranges of the numbers can show in each case of the conditions of the round. In a binary
// search either the lower end rises or the upper one falls.
func (prover *prover) oneMoves(knowledge *roundKnowledge, measures []measure) bool {
	moving := make([]smt.Term, settings.EmptyLength, len(measures))
	for index := range measures {
		moving = append(moving, measures[index].strict)
	}

	return smt.EvidentInCases(prover.rangeQuery(knowledge.known, knowledge.path), smt.Or(moving...))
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

	for _, slot := range current.changedNumbers() {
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

// rangeCandidates are startCandidates and those that only the ranges of the numbers are asked for:
// a number stays on one side of the smallest or largest number that its value in front of the loop
// can be, and two numbers keep the order that the condition of the loop compares.
func (prover *prover) rangeCandidates(current *loop) []candidate {
	candidates := startCandidates(current)
	atStart := prover.startQuery(current)

	for _, slot := range current.changedNumbers() {
		candidates = append(candidates, candidatesBetween("", slot.state, smt.EndsOf(atStart, slot.initial))...)
	}

	return slices.Concat(candidates, prover.comparedCandidates(current), limitCandidates(current))
}

// changedNumbers are the slots of the numbers that a round gives another value.
func (current *loop) changedNumbers() []*loopSlot {
	var changed []*loopSlot

	for _, binding := range current.bindings {
		slot := &current.slots[binding.value]
		if slot.state.Sort == smt.Float && slot.next.Text != slot.state.Text {
			changed = append(changed, slot)
		}
	}

	return changed
}

// limitCandidates are the two orders of the sides of !== in the condition of a loop. A counter that
// starts below the limit of for (let index = 0; index !== limit; index += 1) stays there.
func limitCandidates(current *loop) []candidate {
	if current.guard == nil {
		return nil
	}

	var candidates []candidate

	for _, part := range smt.Conjuncts(*current.guard) {
		if sides := smt.Compared(part); sides != nil && mentionsOnly(part, current.stateEnd) {
			candidates = append(candidates,
				candidate{term: smt.Compare(settings.LessOrEqual, sides.Left, sides.Right), text: ""},
				candidate{term: smt.Compare(settings.GreaterOrEqual, sides.Left, sides.Right), text: ""},
			)
		}
	}

	return candidates
}

// comparedCandidates are the comparisons of two variables that the condition of a do statement
// makes. A round does not begin with them, so they hold only when the loop starts with them.
func (prover *prover) comparedCandidates(current *loop) []candidate {
	if current.node == nil || current.node.Kind != shimast.KindDoStatement {
		return nil
	}

	var candidates []candidate

	facts := slices.DeleteFunc(factsWhile(goesOnWhile(current.node)), func(fact shownFact) bool {
		return fact.relation != isBelow && fact.relation != isAtMost
	})

	for _, fact := range facts {
		left, right := prover.numberIn(current, fact.left), prover.numberIn(current, fact.right)
		if left != nil && right != nil {
			candidates = append(candidates, candidate{term: smt.Compare(settings.LessOrEqual, *left, *right), text: ""})
		}
	}

	return candidates
}

// numberIn is the number at the start of a round of the variable that an expression reads, or nil.
func (prover *prover) numberIn(current *loop, expression *shimast.Node) *smt.Term {
	read := prover.analyzer.variableOf(expression)

	for _, binding := range current.bindings {
		if slot := &current.slots[binding.value]; slot.state.Sort == smt.Float && binding.symbol == read {
			return &slot.state
		}
	}

	return nil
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

	for index := range measures {
		measures[index].strict = doubted.decided(measures[index].strict)
		measures[index].weak = doubted.decided(measures[index].weak)
	}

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
	case smt.Boolean:
		// A flag that is set in one round and never taken back moves once.
		return []measure{
			moving(smt.And(next, smt.Not(state)), smt.Or(next, smt.Not(state))),
			moving(smt.And(smt.Not(next), state), smt.Or(smt.Not(next), state)),
		}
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

// goesOnForCertain is goesOnAgain without what code from outside can change.
func (prover *prover) goesOnForCertain(current *loop) []smt.Term {
	if current.node == nil {
		return nil
	}

	doubted := prover.doubtOf(current, prover.analyzer.growthIn(current.node))

	return conditionsWithout(prover.goesOnAgain(current), doubted.isAbout)
}

// goesOnAgain are the parts of the condition of a loop about the numbers that the next round starts
// with: a round that no further one follows needs no measure. A part that rests on something that
// the loop reads again says nothing about the next time.
func (prover *prover) goesOnAgain(current *loop) []smt.Term {
	if current.guard == nil {
		return nil
	}

	read := map[string]bool{}
	for index := range prover.reads[current.reads.start:current.reads.end] {
		addAll(read, prover.reads[current.reads.start+index].constantsOf())
	}

	parts := slices.DeleteFunc(smt.Conjuncts(*current.guard), func(part smt.Term) bool {
		return !mentionsOnly(part, current.stateEnd) || mentionsAny(part, read) || smt.ReadsText(part)
	})

	return smt.SubstituteAll(parts, current.nextValues())
}

// nextValues are the values that a round gives the state of a loop.
func (current *loop) nextValues() map[string]smt.Term {
	next := map[string]smt.Term{}

	for index := range current.slots {
		if slot := &current.slots[index]; slot.next.Text != "" {
			next[slot.state.Text] = slot.next
		}
	}

	return next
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

		isKept := !read.isAnyOpen(mentioned) && slices.Contains(before, position)
		if isKept || prover.noted.aboutTexts[position] || read.areSteady(mentioned) {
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

		switch {
		case prover.analyzer.givesOwnValue(read.node):
			// Nothing else can change it.
		case found.isSteadyRead(read.node):
			read.addTo(constants.steady, read.constantsOf())
		case found.foreign && read.node != nil:
			read.addTo(constants.open, read.movableOf())
		default:
			read.addTo(constants.open, read.constantsOf())
		}
	}

	return constants
}

// addTo adds constants of a read to others. A variable that says which element is read is no value
// that the list gives.
func (current *readValue) addTo(kind map[string]bool, names []string) {
	for _, constant := range names {
		if !current.index[constant] {
			kind[constant] = true
		}
	}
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
