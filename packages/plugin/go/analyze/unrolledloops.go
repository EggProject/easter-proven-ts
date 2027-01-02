package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A prover that unrolls runs the code of a function with every loop written out: the first
// iterations, one after the other, as a real run has them. Nothing stands for an arbitrary
// iteration, so a disproof there is a run of the program, and a proof there counts when no
// run needs more iterations (bounded model checking, with the unwinding assertion of CBMC:
// https://model-checking.github.io/cbmc-training/faq/loop-unwinding.html).

// unrolledRun is one time that a loop was run iteration by iteration.
type unrolledRun struct {
	node     *shimast.Node
	kind     string
	location string
	// reached is the mark that says whether a run comes to the loop, and ended the marks of
	// the iterations, which say whether the iteration was run to its end or to a jump out of it.
	reached string
	ended   []string
	started []startedIteration
}

// startedIteration is the condition under which an iteration is run, and the number of values
// that were observed before it.
type startedIteration struct {
	condition smt.Term
	observed  int
}

// A mark is a condition that the solver shows beside a counterexample: which iterations the
// run had. What an iteration observed has the mark of the iteration before its label.
const (
	markPrefix    = "\x00mark "
	markSeparator = "\x00 "
)

// mark observes whether the current path is taken, and returns its label.
func (prover *prover) mark(path []smt.Term) string {
	label := markPrefix + strconv.Itoa(prover.marks) + markSeparator
	prover.marks++
	prover.observe = append(prover.observe, smt.Observed{Label: label, Term: smt.And(path...)})

	return label
}

// canUnroll reports whether the prover runs a loop iteration by iteration.
func (prover *prover) canUnroll(specification *loopSpecification) bool {
	return (prover.exactly || prover.unrolling > settings.EmptyLength) && specification.unrollReason == ""
}

// runUnrolled runs the first iterations of a loop, and goes on behind it from every one that
// can be the last. It reports whether no path goes on. The path into one more iteration than
// the limit ends there (cut).
func (prover *prover) runUnrolled(specification *loopSpecification) bool {
	base, first, position := prover.path, len(prover.leaving), prover.unrolledPosition
	defer func() { prover.unrolledPosition = position }()

	run := &unrolledRun{
		node: specification.node, kind: specification.kind,
		location: prover.analyzer.location(prover.file, specification.node), reached: prover.mark(base), ended: nil,
		started: nil,
	}
	prover.runs = append(prover.runs, run)

	unrolled := unrolledLoop{specification: specification, run: run, base: base, first: first, ends: nil}
	prover.unrolledPosition = settings.FirstElement

	for prover.goesInto(&unrolled) && !prover.runUnrolledIteration(&unrolled) {
		prover.unrolledPosition++
	}

	if len(unrolled.ends) == settings.EmptyLength {
		prover.path = base

		return true
	}

	prover.goOnWith(base, unrolled.ends)

	return false
}

// unrolledLoop is a loop that is run iteration by iteration: base is the path to it, first the
// first of the paths that left a statement in it, and ends are the paths behind it.
type unrolledLoop struct {
	specification *loopSpecification
	run           *unrolledRun
	base          []smt.Term
	ends          []leftPath
	first         int
}

// goesInto reports whether a path goes into one more iteration that is written out.
func (prover *prover) goesInto(unrolled *unrolledLoop) bool {
	goesOn := smt.BooleanLiteral(true)
	if !unrolled.specification.guardAfterBody || prover.unrolledPosition > settings.FirstElement {
		goesOn = prover.testLoop(unrolled.specification, &unrolled.ends)
	}

	if goesOn.Text == settings.FalseText {
		return false
	}

	if prover.isWrittenOut(unrolled.specification, goesOn) {
		prover.cut = append(prover.cut, prover.path)

		return false
	}

	prover.iterations++
	prover.skipMissing(unrolled.specification)

	return true
}

// skipMissing leaves the path out on which the array of a loop has no element at the position of
// the iteration, although it is long enough: an earlier call of the callback made it shorter and
// longer again. The method skips this position, which is not written out.
func (prover *prover) skipMissing(specification *loopSpecification) {
	if specification.lengthBefore == nil {
		return
	}

	element := prover.indexRead(specification.iterated, prover.unrolledPosition, specification.node)
	if !element.mayBeAbsent() {
		return
	}

	prover.cut = append(prover.cut, appendTerm(prover.path, *element.absent))
	prover.path = appendTerm(prover.path, smt.Not(*element.absent))
}

// testLoop tests the condition of a loop and returns it: the path on which it is false is one
// of the ends of the loop, and the other one goes on. A prover that wants a number of iterations
// leaves the earlier ends out.
func (prover *prover) testLoop(specification *loopSpecification, ends *[]leftPath) smt.Term {
	prover.step(specification)

	goesOn := prover.goesOn(specification)
	path := prover.path

	switch goesOn.Text {
	case settings.TrueText:
	case settings.FalseText:
		*ends = append(*ends, prover.pathHere(nil))
	default:
		if !prover.exactly || prover.unrolledPosition >= prover.unrolling {
			prover.path = appendTerm(path, smt.Not(goesOn))
			*ends = append(*ends, prover.pathHere(nil))
		}

		prover.path = appendTerm(path, goesOn)
	}

	return goesOn
}

// hasPosition is whether the array of a loop has an element at the position of an iteration. When
// it has become shorter, a method skips all the positions that are left.
func (prover *prover) hasPosition(specification *loopSpecification) smt.Term {
	position := smt.Number(float64(prover.unrolledPosition))
	isThere := compared(settings.LessThan, position, prover.snapshotOf(specification.iterated).length)

	if specification.lengthBefore == nil || isThere.Text == settings.FalseText {
		return isThere
	}

	wasThere := compared(settings.LessThan, position, *specification.lengthBefore)
	if wasThere.Text == settings.FalseText || isThere.Text == settings.TrueText {
		return wasThere
	}

	return smt.And(wasThere, isThere)
}

// goesOn is whether a loop has one more iteration.
func (prover *prover) goesOn(specification *loopSpecification) smt.Term {
	switch {
	case specification.guard != nil:
		return prover.condition(specification.guard)
	case specification.iterated != nil:
		return prover.hasPosition(specification)
	case specification.isEndless:
		return smt.BooleanLiteral(true)
	default:
		hasOneMore := prover.opaqueValue(smt.Boolean,
			"whether "+nodeText(prover.file, specification.node.Expression())+" has one more element").term
		prover.opaque[len(prover.opaque)-singleArgument].witness = prover.canHaveOneMore(specification, hasOneMore)

		return hasOneMore
	}
}

// canHaveOneMore is the witness of whether the object that a loop goes through has one more
// element: when the object is a parameter that the function reads only for the loop, a caller can
// give one without an element and one with a single element. With more of them, a Set or a Map
// never has the same one twice, which the prover does not know. The type of a tuple says how many
// elements it has, so no caller can choose. The members of an object that for...in finds are those
// that can be enumerated, which its type does not say.
func (prover *prover) canHaveOneMore(specification *loopSpecification, hasOneMore smt.Term) *smt.Term {
	iterated := specification.node.Expression()
	if specification.node.Kind == shimast.KindCallExpression {
		iterated = skipOuter(iterated).Expression()
	}

	if !prover.isReadOnce(iterated, specification.node) || !prover.hasOnly(iterated, shimchecker.TypeFlagsObject) ||
		prover.canBeTuple(iterated) {
		return nil
	}

	witness := smt.BooleanLiteral(true)
	if prover.unrolledPosition > settings.FirstElement {
		witness = smt.Not(hasOneMore)
	}

	return &witness
}

// canBeTuple reports whether the type of an expression is a tuple, or a union with one.
func (prover *prover) canBeTuple(expression *shimast.Node) bool {
	current := prover.analyzer.checker.GetTypeAtLocation(expression)

	return slices.ContainsFunc(prover.analyzer.unionParts(current), shimchecker.IsTupleType)
}

// isWrittenOut reports whether the iterations before the current one are as many as a prover
// writes out. An iteration that there is for certain counts only to the limit of every loop: a
// loop up to a number that the code names is written out to its end.
func (prover *prover) isWrittenOut(specification *loopSpecification, goesOn smt.Term) bool {
	limit := prover.unrolling
	if specification.guard != nil && goesOn.Text == settings.TrueText &&
		skipOuter(specification.guard).Kind != shimast.KindTrueKeyword {
		limit = max(limit, settings.MaximumUnrolledIterations)
	}

	return prover.unrolledPosition >= limit || prover.iterations == settings.MaximumRunIterations
}

// step takes the next element of what a loop goes through: that can throw, and it runs the code
// of an iterator.
func (prover *prover) step(specification *loopSpecification) {
	node := specification.node
	if node.Kind != shimast.KindForOfStatement && node.Kind != shimast.KindForInStatement {
		return
	}

	if prover.guarding > settings.EmptyLength {
		prover.canThrowHere(node, prover.path, prover.epoch, prover.newestEpoch)
	}

	prover.implicitRun(node)
}

// runUnrolledIteration runs one iteration, and reports whether no path comes to its end. The
// paths of its breaks are ends of the loop.
func (prover *prover) runUnrolledIteration(unrolled *unrolledLoop) bool {
	specification, run := unrolled.specification, unrolled.run
	observed, started := len(prover.observe), prover.mark(prover.path)
	run.started = append(run.started, startedIteration{condition: smt.And(prover.path...), observed: observed})
	stopped := prover.runBody(specification, unrolled.base, unrolled.first)

	prover.markObserved(observed+singleArgument, started, prover.inIteration(run))

	for _, left := range prover.leaving[unrolled.first:] {
		run.ended = append(run.ended, prover.mark(left.path))
	}

	unrolled.ends = append(unrolled.ends, prover.takenTo(specification.node, unrolled.first)...)

	if stopped {
		return true
	}

	ended := prover.mark(prover.path)
	run.ended = append(run.ended, ended)
	observed = len(prover.observe)

	for _, symbol := range specification.carried {
		if current := prover.state.at(symbol); prover.state.has(symbol) {
			prover.observeValue(symbol.Name()+" after"+strings.TrimPrefix(prover.inIteration(run), " in"), current)
		}
	}

	prover.markObserved(observed, ended, "")

	return false
}

// markObserved labels what an iteration observed with the iteration and with its mark. What an
// iteration of a loop in it observed has a mark of its own.
func (prover *prover) markObserved(first int, mark, suffix string) {
	for index := range prover.observe[first:] {
		current := &prover.observe[first+index]

		switch {
		case strings.HasSuffix(current.Label, markSeparator):
		case strings.HasPrefix(current.Label, markPrefix):
			current.Label += suffix
		default:
			current.Label = mark + current.Label + suffix
		}
	}
}

// inIteration names the current iteration of a loop, counted from 1, in labels. Where the code
// has other loops, it names the loop, too.
func (prover *prover) inIteration(run *unrolledRun) string {
	text := " in iteration " + strconv.Itoa(prover.unrolledPosition+singleArgument)
	if prover.hasSeveralLoops {
		text += " of the " + run.kind + " at " + run.location
	}

	return text
}

// shownRun is a counterexample of a run with the loops written out.
type shownRun struct {
	marks  map[string]bool
	values []smt.Value
}

// unmarked are the values of a counterexample that the iterations it ran observed, and the
// marks that are true in it.
func unmarked(model []smt.Value) shownRun {
	marks := map[string]bool{"": true}

	for _, shown := range model {
		if mark, label := markOf(shown.Label), labelOf(shown.Label); label == "" {
			marks[mark] = shown.Text == settings.TrueText
		}
	}

	values := make([]smt.Value, settings.EmptyLength, len(model))

	for _, shown := range model {
		if mark, label := markOf(shown.Label), labelOf(shown.Label); label != "" && marks[mark] {
			values = append(values, smt.Value{Label: label, Text: shown.Text})
		}
	}

	return shownRun{marks: marks, values: values}
}

// markOf is the mark in front of a label, or "".
func markOf(marked string) string { return strings.TrimSuffix(marked, labelOf(marked)) }

// labelOf is a label without the mark in front of it.
func labelOf(marked string) string {
	if !strings.HasPrefix(marked, markPrefix) {
		return marked
	}

	return marked[strings.Index(marked, markSeparator)+len(markSeparator):]
}

// withFewer says that no loop has started an iteration behind a number of them, before some
// values were observed.
func (prover *prover) withFewer(iterations, observed int) []smt.Term {
	var limits []smt.Term

	for _, run := range prover.runs {
		if iterations < len(run.started) && run.started[iterations].observed < observed {
			limits = append(limits, smt.Not(run.started[iterations].condition))
		}
	}

	return limits
}

// iterationsOf says how often a counterexample ran some loops, in the order of the code: the
// last time it came to each of them.
func (prover *prover) iterationsOf(loops []*loop, marks map[string]bool) string {
	parts := make([]string, settings.EmptyLength, len(loops))

	for _, current := range slices.SortedFunc(slices.Values(loops), startedFirst) {
		text := "without the "

		for _, run := range prover.runs {
			if run.node == current.node && marks[run.reached] {
				count := run.iterations(marks)
				text = "after " + strconv.Itoa(count) + iterationsText(count) + " of the "
			}
		}

		parts = append(parts, text+current.kind+" at "+current.location)
	}

	return strings.Join(parts, ", ")
}

// iterations is how many iterations a counterexample ran.
func (run *unrolledRun) iterations(marks map[string]bool) int {
	return len(slices.DeleteFunc(slices.Clone(run.ended), func(ended string) bool { return !marks[ended] }))
}

// iterationsText is " iteration" or " iterations".
func iterationsText(count int) string {
	if count == singleArgument {
		return " iteration"
	}

	return " iterations"
}
