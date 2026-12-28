package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// This file proves the end of loops that stand in each other. The end of an inner loop can
// follow from what every round of the outer one keeps true, such as that the number to which
// the inner one counts gets no larger, and the end of the outer one from what the inner one
// leaves, such as a position that is not behind the old one. When a loop is judged, the
// loops around it have not run to their end yet, so a loop of a nest that is not proven alone
// is judged again when the outermost one is done, with the facts of all of them together.

// enterLoop notes that the round of a loop runs, inside of those that ran before. A callback
// that a method such as map runs is no loop that is judged, and stands for none here.
func (prover *prover) enterLoop(current *loop, node *shimast.Node, depth int) {
	prover.running = prover.running[:depth]
	if prover.analyzer.loopKind(node) != "" {
		prover.running = append(prover.running, current)
	}
}

// judgedInside gives what takes back the loops that the round which runs now judges from
// here on, because the run does not count.
func (prover *prover) judgedInside() func() {
	if len(prover.running) == settings.EmptyLength {
		return func() {}
	}

	innermost := prover.running[len(prover.running)-singleMember]
	count := len(innermost.inner)

	return func() { innermost.inner = innermost.inner[:count] }
}

// nestedIn is the loop whose round runs a loop, or nil for an outermost one.
func (prover *prover) nestedIn() *loop {
	const loopAndOuter = 2

	if len(prover.running) < loopAndOuter {
		return nil
	}

	return prover.running[len(prover.running)-loopAndOuter]
}

// judgeNest judges the loops again that are not proven alone, when the outermost loop of the
// nest is done, and reports those that stay open.
func (prover *prover) judgeNest(current *loop) {
	if outer := prover.nestedIn(); outer != nil {
		outer.inner = append(outer.inner, current)

		return
	}

	nest := current.withInner()
	open := func(member *loop) bool { return member.open != nil }

	if !slices.ContainsFunc(nest, open) {
		return
	}

	if len(nest) > singleMember {
		prover.closeByNest(nest)
	}

	for _, member := range nest {
		if member.open != nil {
			prover.endings = append(prover.endings, member.open.ending)
		}
	}
}

// closeByNest closes the loops of a nest whose end the facts of the whole nest prove.
func (prover *prover) closeByNest(nest []*loop) {
	facts := prover.factsOfNest(nest)

	for _, member := range nest {
		if member.open != nil && len(member.open.measures) > settings.EmptyLength && prover.movesInNest(member, facts) {
			member.open = nil

			prover.analyzer.noteLimits(member.node)
		}
	}
}

// withInner is a loop with all loops in it, in the order in which they start.
func (current *loop) withInner() []*loop {
	nest := []*loop{current}
	for _, inner := range current.inner {
		nest = append(nest, inner.withInner()...)
	}

	return nest
}

// openLoop is a loop whose end is not proven yet.
type openLoop struct {
	ending unprovenLoop
	// measures are the values of the loop that can move. They are found where the loop is
	// judged first, because they rest on the values of the variables there.
	measures []measure
}

// nestFacts are the predicates that every round of each loop of a nest keeps true.
type nestFacts struct {
	rounds map[*loop]*nestRound
	nest   []*loop
	// drops is the number of the predicates that did not hold.
	drops int
}

// nestRound is what is known about a round of one loop of a nest.
type nestRound struct {
	// isOpen reports whether a term rests on a value that another round can find changed.
	isOpen func(current smt.Term) bool
	// facts are the predicates that every round keeps true.
	facts []candidate
	// atStart and inRound are what they are proven from. A fact about an inner loop is used
	// for the outer ones too. So it rests on nothing that one of these can move, as
	// steadyKnowledge says: the largest size of a list that the outer loop fills, for example.
	atStart, inRound roundKnowledge
	// judged is what the end of the loop is proven from, beside the facts.
	judged roundKnowledge
	// startAsked and roundAsked are the drops at the last question about the start and about
	// a round, or notAsked.
	startAsked, roundAsked int
}

// notAsked says that nothing has been asked about a loop yet.
const notAsked = -1

// factsOfNest are the largest sets of the predicates of startCandidates that hold in all
// rounds of all loops of a nest: Houdini over the whole nest
// (https://ftp.mirrorservice.org/sites/www.bitsavers.org/pdf/dec/tech_reports/SRC-TN-2000-003.pdf,
// https://fastpl.doc.ic.ac.uk/SoftwareReliability/2016-2017/notes/08-Houdini.pdf). Each round
// of the search drops what does not hold when a loop starts, by the facts of the loops that
// started before it, and what one round of the loop does not keep, by these, its own facts
// and those of the loops in it. What is left when nothing is dropped any more holds by
// induction over the run.
func (prover *prover) factsOfNest(nest []*loop) *nestFacts {
	facts := &nestFacts{nest: nest, rounds: map[*loop]*nestRound{}, drops: settings.EmptyLength}
	prover.addRounds(facts, nest[settings.FirstElement], nil)

	for before := notAsked; before != facts.drops; {
		before = facts.drops

		// The questions about the start cost little, and what they drop makes the others smaller.
		for _, member := range nest {
			prover.dropUnstarted(facts, member)
		}

		for _, member := range nest {
			prover.dropUnkept(facts, member)
		}
	}

	return facts
}

// dropUnstarted drops the facts of a loop that do not hold when it starts. Nothing is asked
// again while no fact of the nest is gone since the last question.
func (prover *prover) dropUnstarted(facts *nestFacts, member *loop) {
	round := facts.rounds[member]
	if round.startAsked == facts.drops || len(round.facts) == settings.EmptyLength {
		return
	}

	round.startAsked = facts.drops
	facts.keep(round, prover.initiatedBehind(
		member, round.facts, &round.atStart, facts.before(member, round, member.entryPath)))
}

// dropUnkept drops the facts of a loop that a round of it does not keep, like dropUnstarted.
func (prover *prover) dropUnkept(facts *nestFacts, member *loop) {
	round := facts.rounds[member]
	if round.roundAsked == facts.drops || len(round.facts) == settings.EmptyLength {
		return
	}

	round.roundAsked = facts.drops
	facts.keep(round, prover.keptInRound(member, round, facts.around(member, round)))
}

// keep gives a loop the facts that are left.
func (facts *nestFacts) keep(round *nestRound, left []candidate) {
	facts.drops += len(round.facts) - len(left)
	round.facts = left
}

// nestCandidates are the predicates that a nest is asked for: those of startCandidates, and
// that every variable of the loop has a value.
func nestCandidates(current *loop) []candidate {
	candidates := startCandidates(current)

	for _, binding := range current.bindings {
		if absent := current.slots[binding.absent].state; absent.Text != settings.FalseText {
			candidates = append(candidates, candidate{term: smt.Not(absent), text: ""})
		}
	}

	known := map[string]bool{}

	return slices.DeleteFunc(candidates, func(current candidate) bool {
		isKnown := known[current.term.Text]
		known[current.term.Text] = true

		return isKnown
	})
}

// addRounds finds what is known about a loop and about the loops in it.
func (prover *prover) addRounds(facts *nestFacts, current *loop, outer *nestRound) {
	round := prover.nestRoundOf(current, outer)
	facts.rounds[current] = round

	for _, inner := range current.inner {
		prover.addRounds(facts, inner, round)
	}
}

// nestRoundOf is what is known about the rounds of a loop that every loop around it leaves
// as it is.
func (prover *prover) nestRoundOf(current *loop, outer *nestRound) *nestRound {
	found := prover.analyzer.growthIn(current.node)
	doubted := prover.doubtOf(current, found)
	knowledge := prover.knowledgeOf(current, current.node)
	read := readConstants{steady: map[string]bool{}, open: map[string]bool{}}

	if len(knowledge.known) < len(prover.allPositions()) {
		read = prover.constantsReadIn(current, found)
	}

	isOpen := func(term smt.Term) bool {
		mentioned := map[string]bool{}
		addConstants(mentioned, term)

		return doubted.isAbout(term) || read.isAnyOpen(mentioned) || outer != nil && outer.isOpen(term)
	}

	endPath := make([]smt.Term, settings.EmptyLength, len(current.endPath))
	for _, condition := range current.endPath {
		endPath = append(endPath, prover.overState(condition, current))
	}

	round := &nestRound{
		isOpen:  isOpen,
		facts:   nestCandidates(current),
		atStart: prover.withoutTexts(roundKnowledge{known: prover.knownAtStart(current), path: current.entryPath}),
		inRound: prover.withoutTexts(roundKnowledge{known: knowledge.known, path: endPath}),
		judged:  prover.withoutTexts(knowledge),

		startAsked: notAsked, roundAsked: notAsked,
	}
	round.atStart.dropOpen(isOpen, outer)
	round.inRound.dropOpen(isOpen, outer)

	return round
}

// dropOpen takes away what another round can find changed: the open conditions, and the
// hypotheses that the round around does not rest on.
func (knowledge *roundKnowledge) dropOpen(isOpen func(current smt.Term) bool, outer *nestRound) {
	knowledge.path = conditionsWithout(knowledge.path, isOpen)

	if outer != nil {
		knowledge.known = slices.DeleteFunc(knowledge.known, func(position int) bool {
			return !slices.Contains(outer.inRound.known, position)
		})
	}
}

// before are the facts of the loops that started before a loop: those around it, and those
// that a round of these has run to their end. reached are conditions that hold.
func (facts *nestFacts) before(member *loop, round *nestRound, reached []smt.Term) []smt.Term {
	var terms []smt.Term

	for _, other := range facts.nest {
		if other == member {
			break
		}

		terms = append(terms, facts.of(other, round, reached)...)
	}

	return terms
}

// around are the facts that a round of a loop can rest on: those of before, its own, and
// those of the loops in it.
func (facts *nestFacts) around(member *loop, round *nestRound) []smt.Term {
	terms := facts.before(member, round, member.endPath)
	for _, inner := range member.withInner() {
		terms = append(terms, facts.of(inner, round, member.endPath)...)
	}

	return terms
}

// of are the facts of a loop that a round can use. They hold only where the loop is reached:
// nothing is known about the numbers of a loop in a branch that does not run.
func (facts *nestFacts) of(member *loop, round *nestRound, reached []smt.Term) []smt.Term {
	usable := slices.DeleteFunc(candidateTerms(facts.rounds[member].facts), round.isOpen)
	if len(usable) == settings.EmptyLength {
		return nil
	}

	open := slices.DeleteFunc(slices.Clone(member.entryPath), func(condition smt.Term) bool {
		return slices.ContainsFunc(reached, func(holds smt.Term) bool { return holds.Text == condition.Text })
	})
	if len(open) == settings.EmptyLength {
		return []smt.Term{smt.And(usable...)}
	}

	return []smt.Term{smt.Or(smt.Not(smt.And(open...)), smt.And(usable...))}
}

// initiatedBehind are the candidates that hold when a loop starts, by facts about the
// loops that started before it.
func (prover *prover) initiatedBehind(
	current *loop, candidates []candidate, knowledge *roundKnowledge, facts []smt.Term,
) []candidate {
	start := map[string]smt.Term{}
	for index := range current.slots {
		start[current.slots[index].state.Text] = current.slots[index].initial
	}

	return prover.holding(knowledge.known, slices.Concat(knowledge.path, facts), candidates, start)
}

// keptInRound are the facts of a loop that one round keeps true.
func (prover *prover) keptInRound(member *loop, round *nestRound, facts []smt.Term) []candidate {
	end := map[string]smt.Term{}
	for index := range member.slots {
		end[member.slots[index].state.Text] = member.slots[index].next
	}

	return prover.holding(round.inRound.known, slices.Concat(round.inRound.path, facts), round.facts, end)
}

// movesInNest reports whether a value of a loop is proven to move in every round, by the
// facts of its nest.
func (prover *prover) movesInNest(member *loop, facts *nestFacts) bool {
	round := facts.rounds[member]
	knowledge := round.judged

	if slices.ContainsFunc(member.open.measures, func(moved measure) bool { return smt.ReadsText(moved.strict) }) {
		knowledge = prover.knowledgeOf(member, member.node)
	}

	knowledge.path = slices.Concat(knowledge.path, facts.around(member, round))

	return prover.moves(&knowledge, member.open.measures)
}

// withoutTexts is what is known without the conditions that ask something of a text: these
// questions cost z3 the most, and a fact about a number seldom follows from one. That the
// length of a text is an integer in its bounds is a condition of its own.
func (prover *prover) withoutTexts(knowledge roundKnowledge) roundKnowledge {
	return roundKnowledge{
		path: conditionsWithout(knowledge.path, smt.ReadsText),
		known: slices.DeleteFunc(slices.Clone(knowledge.known), func(position int) bool {
			return smt.ReadsText(prover.hypotheses[position])
		}),
	}
}

// hasNumericEnd reports whether a loop goes on by a condition of its own, and not by the
// elements of a value.
func hasNumericEnd(node *shimast.Node) bool {
	return node.Kind != shimast.KindForOfStatement && node.Kind != shimast.KindForInStatement &&
		node.Kind != shimast.KindCallExpression
}
