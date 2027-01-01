package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// loopEnd is what the prover found out about the end of a loop: it ends when
// reason is "" and it is not endless.
type loopEnd struct {
	// reason says why the end is not proven.
	reason string
	// values are the values with which an endless loop never ends.
	values string
	// endless says that a run reaches the loop and never leaves it.
	endless bool
	// waits says that the loop waits for something that nothing in it brings
	// closer.
	waits bool
}

func provenEnd() loopEnd { return loopEnd{reason: "", values: "", endless: false, waits: false} }

func openEnd(reason string) loopEnd {
	return loopEnd{reason: reason, values: "", endless: false, waits: false}
}

func waitingEnd(reason string) loopEnd {
	return loopEnd{reason: reason, values: "", endless: false, waits: true}
}

// The reasons the end of a loop is not proven.
const (
	noMeasure      = "no number and no text of the loop is proven to rise or to fall in every round"
	notRun         = "the prover does not run the code around the loop, so nothing is known about its rounds"
	waitsUnchanged = "no variable of the loop changes in a way that brings its end closer: it only waits until " +
		"something else changes"
	waitsOutside = "every round waits for something outside the loop, and nothing shows that it comes: the input " +
		"can be endless"
)

// loopRound is a round of a loop that is being run: the paths on which continue
// ends it.
type loopRound struct {
	loop *shimast.Node
	ends []roundEnd
}

// roundEnd is the state and the path at a continue.
type roundEnd struct {
	state *sharedMap[*shimast.Symbol, value]
	path  []smt.Term
}

// loopKinds names each kind of loop statement in messages.
func loopKinds() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindForStatement:   "for loop",
		shimast.KindWhileStatement: "while loop",
		shimast.KindDoStatement:    "do...while loop",
		shimast.KindForOfStatement: "for...of loop",
		shimast.KindForInStatement: "for...in loop",
	}
}

// loopKind names the kind of a loop, or is "" for a node that is none: a loop
// statement, or a call of forEach whose callback the prover runs.
func (analyzer *Analyzer) loopKind(node *shimast.Node) string {
	if kind, found := loopKinds()[node.Kind]; found {
		return kind
	}

	if node.Kind == shimast.KindCallExpression && analyzer.isInlinedForEach(node) {
		return "forEach loop"
	}

	return ""
}

// judgeLoop decides whether a loop ends, after one arbitrary round of it has
// run, and reports it when not. Bounded unrolling runs only rounds that the
// arbitrary one covers.
func (prover *prover) judgeLoop(current *loop, specification *loopSpecification) {
	node := specification.node
	if prover.unrolledPosition != notUnrolling || prover.unjudged || prover.analyzer.loopKind(node) == "" {
		return
	}

	current.node = node
	end := prover.endOf(current, node)
	current.open = prover.openLoopOf(node, end)

	if current.open != nil && !end.endless && hasNumericEnd(node) {
		current.open.measures = prover.measuresOf(current, node)
	}

	prover.judgeNest(current)
}

// endOf decides whether a loop ends. A loop on which no path comes back to its
// start has one round. In a generator, other code runs at every yield, so whether
// a loop there comes back or ends is decided with the readers of the generator.
func (prover *prover) endOf(current *loop, node *shimast.Node) loopEnd {
	if slices.ContainsFunc(current.endPath, isFalse) {
		// checkTraversals asks for the end of a loop over elements once more.
		prover.analyzer.noteEnd(node, true)

		return provenEnd()
	}

	if prover.endsInGenerator(node) {
		return provenEnd()
	}

	switch {
	case node.Kind == shimast.KindForOfStatement || node.Kind == shimast.KindCallExpression:
		return prover.endOfRounds(current, node)
	case prover.movesList(node) || prover.hasMeasure(current, node):
		prover.analyzer.noteLimits(node)

		return provenEnd()
	case prover.analyzer.structures.ofLoop(node).isEnded:
		return provenEnd()
	case prover.analyzer.endsOnPage(node):
		return provenEnd()
	default:
		return prover.unprovenEnd(current, node)
	}
}

// endOfRounds decides whether a loop over elements ends: the elements do, or a value of
// the loop allows only finitely many rounds, whatever gives the elements. Each step of an
// iterator of the program is proven to end on its own.
func (prover *prover) endOfRounds(current *loop, node *shimast.Node) loopEnd {
	end := prover.endOfIteration(node)
	if end.reason == "" {
		return end
	}

	isEnding := prover.hasMeasure(current, node) || prover.analyzer.structures.ofLoop(node).isEnded
	prover.analyzer.noteEnd(node, isEnding)

	if !isEnding {
		return end
	}

	prover.analyzer.noteLimits(node)

	return provenEnd()
}

// unprovenEnd is the end of a loop without a measure: it never ends when values are
// found that lead into every next round, and otherwise it is open.
func (prover *prover) unprovenEnd(current *loop, node *shimast.Node) loopEnd {
	if values, endless := prover.endlessValues(current, node); endless {
		return loopEnd{reason: "", values: values, endless: true, waits: false}
	}

	return prover.openEndOf(node)
}

// endsInGenerator reports whether a loop that belongs directly to a generator
// function ends by the rules for generators.
func (prover *prover) endsInGenerator(node *shimast.Node) bool {
	function := outerFunction(node)

	return function != nil && function.BodyData() != nil && function.BodyData().AsteriskToken != nil &&
		prover.generatorLoopEnds(node)
}

// openEndOf says why no measure is found for a loop: a list in its condition can
// grow, or it waits for something that none of its own variables brings closer.
func (prover *prover) openEndOf(node *shimast.Node) loopEnd {
	if missing := prover.analyzer.structures.ofLoop(node).missing; missing != nil {
		return openEnd("the loop walks along the parts of a value, but " + prover.analyzer.structures.describe(missing))
	}

	if list := prover.analyzer.growthIn(node).growingLimit(goesOnWhile(node)); list != nil {
		return openEnd(prover.growingList(list))
	}

	switch {
	case contains(node, func(part *shimast.Node) bool { return part.Kind == shimast.KindAwaitExpression }):
		return waitingEnd(waitsOutside)
	case !contains(node, prover.changesVariableAround(node)) && contains(node, waitsFor):
		return waitingEnd(waitsUnchanged)
	default:
		return openEnd(noMeasure)
	}
}

// growingLimit is the first list or text whose length is a limit in the condition of
// a loop and that can get longer, or nil. The condition is nil when there is none.
func (found *growth) growingLimit(condition *shimast.Node) *shimast.Node {
	if condition == nil {
		return nil
	}

	for _, part := range conjunctsOf(condition) {
		larger := lessThan(part).larger
		if larger != nil && larger.Kind == shimast.KindPropertyAccessExpression &&
			larger.Name().Text() == lengthProperty && !found.keepsSize(larger.Expression()) {
			return larger.Expression()
		}
	}

	return nil
}

// changesVariableAround reports for a node of a loop whether it assigns a variable
// that is declared in front of the loop.
func (prover *prover) changesVariableAround(loop *shimast.Node) func(node *shimast.Node) bool {
	return func(node *shimast.Node) bool {
		if node.Kind != shimast.KindIdentifier || !isWriteTarget(node) {
			return false
		}

		symbol := prover.analyzer.checker.GetSymbolAtLocation(node)

		return symbol != nil && symbol.ValueDeclaration() != nil && startsBefore(symbol.ValueDeclaration(), loop)
	}
}

// startsBefore reports whether a variable is declared in front of a loop, or in its
// head.
func startsBefore(declaration, loop *shimast.Node) bool {
	return !isInside(declaration, loop) || loop.Kind == shimast.KindForStatement &&
		isInside(declaration, loop.AsForStatement().Initializer)
}

// waitsFor reports whether a node can give something else in the next round
// although no variable of the loop has changed.
func waitsFor(node *shimast.Node) bool {
	return node.Kind == shimast.KindCallExpression || node.Kind == shimast.KindIdentifier ||
		node.Kind == shimast.KindPropertyAccessExpression
}

// contains reports whether code has a node that is asked for, outside of the
// functions that are written in it.
func contains(code *shimast.Node, asked func(node *shimast.Node) bool) bool {
	found := false

	code.ForEachChild(func(part *shimast.Node) bool {
		found = asked(part) || !shimast.IsFunctionLike(part) && contains(part, asked)

		return found
	})

	return found
}

func isFalse(current smt.Term) bool { return current.Text == settings.FalseText }

// reportEnd reports a loop that is endless or that is not proven to end.
func (prover *prover) reportEnd(node *shimast.Node, end loopEnd) {
	if open := prover.openLoopOf(node, end); open != nil {
		prover.endings = append(prover.endings, open.ending)
	}
}

// openLoopOf is the loop with its message when it is endless or not proven to end, or nil.
func (prover *prover) openLoopOf(node *shimast.Node, end loopEnd) *openLoop {
	prover.judged[node] = true

	if end.reason == "" && !end.endless || prover.isReportedAsTraversal(node) {
		return nil
	}

	analyzer := prover.analyzer
	report := &diagnostic.EndingReport{
		Location: analyzer.location(prover.file, node), Function: prover.name, Loop: analyzer.loopKind(node),
		Reason: end.reason, Values: end.values, Waits: end.waits, Hypotheses: slices.Clone(prover.hypothesisText),
	}

	ending := unprovenLoop{loop: node, code: diagnostic.Unproven, message: ""}
	if end.endless {
		ending.code, ending.message = diagnostic.Disproved, report.FormatEndless()
	} else {
		ending.message = report.Format()
	}

	return &openLoop{ending: ending, measures: nil}
}

// unprovenLoop is a loop whose end is not proven, with its message. It is reported when
// the scope is done, because the run that found it can be dropped (runRepeated).
type unprovenLoop struct {
	loop    *shimast.Node
	message string
	code    diagnostic.Code
}

// reportEndings reports the loops whose end is not proven.
func (prover *prover) reportEndings() {
	for _, ending := range prover.endings {
		prover.analyzer.report(prover.file, ending.loop, ending.code, ending.message)
	}
}

// isReportedAsTraversal reports whether checkTraversals has a message for a
// for...of statement or a forEach, so that one loop gets one message. That check
// also finds a state that comes back, which disproves the end.
func (prover *prover) isReportedAsTraversal(node *shimast.Node) bool {
	return (node.Kind == shimast.KindForOfStatement || node.Kind == shimast.KindCallExpression) &&
		prover.reasonOfTraversal(node) != ""
}

// judgeApart runs a loop that the prover does not analyse, because of break,
// continue, a label or for await, only to judge its end and that of the loops in
// it. What it finds out about the values is dropped, as in bounded unrolling, and
// the loops in it are not judged a second time by the run that follows.
func (prover *prover) judgeApart(statement *shimast.Node) {
	if prover.unjudged || prover.unrolledPosition != notUnrolling {
		return
	}

	state, path, readByIndex := prover.state.copied(), prover.path, prover.readByIndex
	obligations, observe := len(prover.obligations), len(prover.observe)
	text, loops := len(prover.hypothesisText), len(prover.loops)

	ends := prover.roundEnds()

	prover.runLoopStatement(statement)
	prover.dropRoundEnds(ends)

	prover.state, prover.path, prover.readByIndex = state, path, readByIndex
	prover.obligations, prover.observe = prover.obligations[:obligations], prover.observe[:observe]
	prover.hypothesisText, prover.loops = prover.hypothesisText[:text], prover.loops[:loops]
}

// roundEnds counts how often continue has ended each round that is being run.
func (prover *prover) roundEnds() []int {
	ends := make([]int, settings.EmptyLength, len(prover.rounds))
	for _, round := range prover.rounds {
		ends = append(ends, len(round.ends))
	}

	return ends
}

// dropRoundEnds takes back what a run that does not count has added to the rounds.
func (prover *prover) dropRoundEnds(ends []int) {
	for index, round := range prover.rounds {
		round.ends = round.ends[:ends[index]]
	}
}

// withoutJudging runs code whose loops judgeApart has judged.
func (prover *prover) withoutJudging(run func()) {
	unjudged := prover.unjudged
	prover.unjudged = true

	run()

	prover.unjudged = unjudged
}

// runRound runs the body of a loop and joins the paths on which continue ends the
// round with the one that reaches the end of the body. It reports whether the
// round ends on no path.
func (prover *prover) runRound(loop, body *shimast.Node) bool {
	round := &loopRound{loop: loop, ends: nil}
	prover.rounds = append(prover.rounds, round)
	stopped := prover.executeStatement(body)
	prover.rounds = prover.rounds[:len(prover.rounds)-singleArgument]

	for _, end := range round.ends {
		if stopped {
			prover.state, prover.path, stopped = end.state, end.path, false

			continue
		}

		continued := prover.freshVariable(smt.Boolean)
		prover.state = mergeState(continued, end.state, prover.state)
		prover.path = []smt.Term{smt.IfThenElse(continued, smt.And(end.path...), smt.And(prover.path...))}
	}

	return stopped
}

// executeContinue records the end of a round for the loop that a continue
// belongs to. A finally block around it still runs, so what that block assigns is
// unknown.
func (prover *prover) executeContinue(statement *shimast.Node) bool {
	loop := continuedLoop(statement)

	for _, round := range prover.rounds {
		if round.loop != loop {
			continue
		}

		state := prover.state
		prover.state = state.copied()
		prover.havocFinally(statement, loop)

		round.ends = append(round.ends, roundEnd{state: prover.state, path: prover.path})
		prover.state = state
	}

	return true
}

// havocFinally forgets what the finally blocks between a jump and its loop assign.
func (prover *prover) havocFinally(jump, loop *shimast.Node) {
	for node := jump; node != loop; node = node.Parent {
		if block := finallyAfter(node); block != nil {
			prover.havoc(block, "assigned in a finally block")
		}
	}
}

// continuedLoop is the loop whose next round a continue starts, or nil.
func continuedLoop(statement *shimast.Node) *shimast.Node {
	label := statement.AsContinueStatement().Label

	for node := statement.Parent; node != nil && !shimast.IsFunctionLike(node); node = node.Parent {
		if _, isLoop := loopKinds()[node.Kind]; isLoop && (label == nil || hasLabel(node, label)) {
			return node
		}
	}

	return nil
}

// executeLabeled runs a statement behind a label. A loop there is judged from the
// state in front of the label.
func (prover *prover) executeLabeled(statement *shimast.Node) bool {
	inner := statement
	for inner.Kind == shimast.KindLabeledStatement {
		inner = inner.AsLabeledStatement().Statement
	}

	if _, isLoop := loopKinds()[inner.Kind]; !isLoop || inner.Kind == shimast.KindForInStatement {
		prover.executeUnknown(statement)

		return false
	}

	prover.judgeApart(inner)
	prover.withoutJudging(func() { prover.executeUnknown(statement) })

	return false
}

// executeForIn runs a for...in statement, which the prover does not analyse.
func (prover *prover) executeForIn(statement *shimast.Node) bool {
	if !prover.unjudged && prover.unrolledPosition == notUnrolling {
		end := provenEnd()
		if !prover.endsInGenerator(statement) {
			end = prover.endOfIteration(statement)
		}

		prover.reportEnd(statement, end)
	}

	prover.executeUnknown(statement)

	return false
}

// skip records the loops of statements that no path reaches: they never run.
func (prover *prover) skip(statements []*shimast.Node) {
	for _, statement := range statements {
		prover.eachLoop(statement, func(loop *shimast.Node) { prover.judged[loop] = true })
	}
}

// judgeSkippedLoops reports every loop of the scope that the prover did not run,
// so that no loop stays without an answer.
func (prover *prover) judgeSkippedLoops() {
	for _, code := range prover.parts {
		if code != nil && !shimast.IsFunctionLike(code) {
			prover.eachLoop(code, prover.judgeSkippedLoop)
		}
	}
}

func (prover *prover) judgeSkippedLoop(loop *shimast.Node) {
	if !prover.judged[loop] {
		prover.reportEnd(loop, openEnd(notRun))
	}
}

// eachLoop visits the loops of code that is proven as a part of the scope: not
// those of another function, of a class static block and of the initial value of
// a field, which are proven on their own, but those in the callback of a forEach
// that the prover runs.
func (prover *prover) eachLoop(code *shimast.Node, found func(loop *shimast.Node)) {
	if prover.analyzer.loopKind(code) != "" {
		found(code)
	}

	code.ForEachChild(func(part *shimast.Node) bool {
		switch {
		case shimast.IsFunctionLike(part) && !prover.analyzer.isInlinedForEachCallback(part),
			part.Kind == shimast.KindClassStaticBlockDeclaration,
			code.Kind == shimast.KindPropertyDeclaration && code.Initializer() == part:
		default:
			prover.eachLoop(part, found)
		}

		return false
	})
}
