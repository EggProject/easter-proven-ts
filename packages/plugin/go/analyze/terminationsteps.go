package analyze

import (
	"math"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// stepsToLimit are the values that a number of a loop goes through on its way to a constant that ends
// the loop: start, start + step, start + 2 * step, up to limit. In while (n !== 10) { n += 2; } behind
// n = 0 the number never leaves 0, 2, 4, 6, 8, 10, because 10 is one of these values: the distance is a
// multiple of the step. This is the analysis of congruences of Granger
// (https://www.es.mdu.se/pdf_publications/1153.pdf).
type stepsToLimit struct {
	slot  *loopSlot
	start float64
	step  float64
	limit float64
}

// movesBySteps is hasMeasure for a loop that a number leaves only when it is equal to a constant.
func (prover *prover) movesBySteps(current *loop, knowledge roundKnowledge, measures []measure) bool {
	if len(measures) == settings.EmptyLength {
		return false
	}

	var between []smt.Term

	for _, compared := range prover.comparedNumbers(current) {
		if steps := prover.stepsOf(current, &knowledge, compared); steps != nil && prover.reaches(&knowledge, steps) {
			between = append(between, steps.between())
		}
	}

	if len(between) == settings.EmptyLength {
		return false
	}

	knowledge.path = slices.Concat(knowledge.path, between)

	return prover.moves(&knowledge, measures)
}

// comparedNumber is a number of a loop that the loop compares with a constant.
type comparedNumber struct {
	slot  *loopSlot
	limit float64
}

// comparedNumbers are the numbers that a loop compares with a constant by === or !==, and that only the
// loop itself changes while it runs.
func (prover *prover) comparedNumbers(current *loop) []comparedNumber {
	if current.node == nil {
		return nil
	}

	var numbers []comparedNumber

	contains(current.node, func(part *shimast.Node) bool {
		if part.Kind == shimast.KindBinaryExpression && isEquality(part.AsBinaryExpression().OperatorToken.Kind) {
			compared := part.AsBinaryExpression()
			numbers = append(numbers, prover.numberMeeting(current, compared.Left, compared.Right)...)
			numbers = append(numbers, prover.numberMeeting(current, compared.Right, compared.Left)...)
		}

		return false
	})

	return numbers
}

// numberMeeting is the number of a loop on one side of a comparison with the constant on the other side.
func (prover *prover) numberMeeting(current *loop, compared, limit *shimast.Node) []comparedNumber {
	slot := prover.ownNumber(current, compared)
	number, isFinite := prover.analyzer.finiteNumber(limit)

	if slot == nil || !isFinite {
		return nil
	}

	return []comparedNumber{{slot: slot, limit: number}}
}

// ownNumber is the slot of a number that an expression names, when only the rounds of the loop change
// it, or nil.
func (prover *prover) ownNumber(current *loop, expression *shimast.Node) *loopSlot {
	symbol := prover.analyzer.variableOf(expression)

	position := slices.IndexFunc(current.bindings, func(binding loopBinding) bool { return binding.symbol == symbol })
	if symbol == nil || position == notFound || prover.volatile[current.bindings[position].name] ||
		prover.analyzer.growthIn(current.node).isAssignedElsewhere(symbol) {
		return nil
	}

	slot := &current.slots[current.bindings[position].value]
	if slot.state.Sort != smt.Float || slot.next.Text == slot.state.Text {
		return nil
	}

	return slot
}

// stepsOf are the steps of a number from its value in front of the loop, which has to be known, to the
// limit, or nil when a step of the first round does not lead there. All of them are integers up to
// 2^53 - 1, whose sums are exact. What a round after the first one does is asked in reaches.
func (prover *prover) stepsOf(current *loop, knowledge *roundKnowledge, compared comparedNumber) *stepsToLimit {
	first := smt.EndsOf(prover.startQuery(current), compared.slot.initial)
	start, limit := first.Low, compared.limit

	if first.High != start || !isSafeInteger(start) || !isSafeInteger(limit) || start == limit {
		return nil
	}

	// The ends say nothing about NaN.
	isStart := candidate{term: smt.Compare(sameNumber, compared.slot.state, smt.Number(start)), text: ""}
	if len(prover.initiated(current, []candidate{isStart})) == settings.EmptyLength {
		return nil
	}

	atStart := map[string]smt.Term{compared.slot.state.Text: smt.Number(start)}
	next := smt.EndsOf(
		prover.rangeQuery(knowledge.known, nil), smt.Substitute(compared.slot.next, atStart),
	)

	// A round that can leave the number as it is has both ends.
	for _, end := range []float64{next.Low, next.High} {
		step := end - start
		if isSafeInteger(step) && step*(limit-start) > settings.Zero && math.Mod(limit-start, step) == settings.Zero {
			return &stepsToLimit{slot: compared.slot, start: start, step: step, limit: limit}
		}
	}

	return nil
}

// isSafeInteger reports whether a number is an integer for which sums with its neighbors are exact.
func isSafeInteger(number float64) bool {
	return number == math.Trunc(number) && math.Abs(number) <= smt.LargestSafeInteger
}

// reaches proves by induction that the number has one of the values of the steps at the start of every
// round. It has the first one in front of the loop. In a round that another one follows it makes
// exactly one step, or none, and it was not at the limit, or is not there at the end: so it goes to the
// next value and not past the limit.
func (prover *prover) reaches(knowledge *roundKnowledge, steps *stepsToLimit) bool {
	round := roundKnowledge{
		known: knowledge.known,
		path:  slices.Concat(knowledge.path, []smt.Term{steps.between(), smt.IsInteger(steps.slot.state)}),
	}
	state, next := steps.slot.state, steps.slot.next
	stepped := smt.Arithmetic(addition, state, smt.Number(steps.step))

	return prover.holds(&round, smt.Or(smt.Compare(sameNumber, next, state), smt.Compare(sameNumber, next, stepped))) &&
		(prover.holds(&round, smt.Not(smt.Compare(sameNumber, state, smt.Number(steps.limit)))) ||
			prover.holds(&round, smt.Not(smt.Compare(sameNumber, next, smt.Number(steps.limit)))))
}

// between says that the number lies between the two ends.
func (steps *stepsToLimit) between() smt.Term {
	return smt.And(
		smt.Compare(settings.GreaterOrEqual, steps.slot.state, smt.Number(min(steps.start, steps.limit))),
		smt.Compare(settings.LessOrEqual, steps.slot.state, smt.Number(max(steps.start, steps.limit))),
	)
}
