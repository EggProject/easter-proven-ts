package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// More that can stay true in a loop, for the obligations that the candidates of every loop do
// not decide: how two numbers compare that the loop changes, or one and its value from before
// the loop, and how they compare with the number of iterations. Each loop counts its iterations
// for that, also where the code does not.

// countIterations makes the number of iterations a part of the state of a loop.
func (prover *prover) countIterations(current *loop, specification *loopSpecification) {
	count := prover.freshVariable(smt.Float)
	current.count, current.length = &count, specification.length
	current.stateNames[count.Text] = true
	current.slots = append(current.slots, loopSlot{
		state: count, initial: smt.Number(settings.Zero), label: "the number of iterations",
		next: smt.Arithmetic(addition, count, smt.Number(firstLength)), isElement: false,
	})
}

// startsCounted says that an iteration over an array has an element at its position.
func (prover *prover) startsCounted(current *loop) {
	if current.count != nil && current.length != nil {
		prover.path = appendTerm(prover.path, smt.Compare(settings.LessThan, *current.count, *current.length))
	}
}

// afterLast says that an array has as many elements as there were iterations over it.
func afterLast(current *loop) []smt.Term {
	if current.count == nil || current.length == nil {
		return nil
	}

	return []smt.Term{smt.Compare("===", *current.count, *current.length)}
}

// strongerCandidates compare the numbers of a loop with each other.
func strongerCandidates(current *loop) []candidate {
	slots := slices.DeleteFunc(slices.Clone(current.slots), func(slot loopSlot) bool {
		return slot.state.Sort != smt.Float || slot.isElement
	})
	numbers := make([]namedNumber, settings.EmptyLength, len(slots))
	others := make([]namedNumber, settings.EmptyLength, len(slots))

	for index := range slots {
		slot := &slots[index]
		numbers = append(numbers, namedNumber{text: slot.label, term: slot.state})
		others = append(others, namedNumber{text: slot.label + " before the loop", term: slot.initial})
	}

	if current.length != nil {
		others = append(others, namedNumber{text: "the length of the array", term: *current.length})
	}

	var candidates []candidate

	for index, number := range numbers {
		candidates = append(
			candidates,
			candidate{element: nil, term: smt.IsInteger(number.term), text: number.text + " is an integer"},
		)

		for _, other := range slices.Concat(numbers[index+singleArgument:], others) {
			candidates = append(candidates, number.comparedWith(other)...)
		}
	}

	return candidates
}

// namedNumber is a number and what a message calls it.
type namedNumber struct {
	text string
	term smt.Term
}

// comparedWith are the candidates that compare a number with another one.
func (number namedNumber) comparedWith(other namedNumber) []candidate {
	operators := []string{"===", settings.LessOrEqual, settings.GreaterOrEqual}
	compared := make([]candidate, settings.EmptyLength, len(operators))

	for _, operator := range operators {
		compared = append(compared, candidate{
			element: nil,
			term:    smt.Compare(operator, number.term, other.term),
			text:    number.text + " " + operator + " " + other.text,
		})
	}

	return compared
}
