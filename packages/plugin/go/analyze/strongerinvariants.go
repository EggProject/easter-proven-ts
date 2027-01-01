package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// More that can stay true in a loop, for the obligations that the candidates of every loop do
// not decide: how two numbers compare that the loop changes, or one and its value from before
// the loop or from its code, and how they compare with the number of iterations, and whether a
// variable has the element of the last iteration. Each loop counts its iterations for that, also
// where the code does not.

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

// followElements makes the element of the iteration before a part of the state of a loop over an
// array that stays as it is, so that a variable can be compared with it.
func (prover *prover) followElements(current *loop, specification *loopSpecification) {
	if specification.iterated == nil || specification.length == nil {
		return
	}

	name := iterationName(specification.node)
	if name == nil {
		return
	}

	sort, isScalar := prover.analyzer.sortOfType(name)
	if !isScalar {
		return
	}

	previous := prover.freshVariable(sort)
	current.previous = len(current.slots)
	current.stateNames[previous.Text] = true
	current.slots = append(current.slots, loopSlot{
		state: previous, initial: prover.freshVariable(sort), label: "the element of the last iteration",
		next: previous, isElement: true,
	})
}

// iterationName is the new variable that has the element of an iteration, or nil.
func iterationName(code *shimast.Node) *shimast.Node {
	if code.Kind == shimast.KindForOfStatement {
		return loopVariable(code.AsForInOrOfStatement().Initializer)
	}

	if code.Kind != shimast.KindCallExpression {
		return nil
	}

	parameters := skipOuter(code.Arguments()[settings.FirstElement]).Parameters()
	if len(parameters) != singleParameter || parameters[settings.FirstElement].Name().Kind != shimast.KindIdentifier {
		return nil
	}

	return parameters[settings.FirstElement].Name()
}

// endsWithElement notes the element of an iteration at its end.
func (current *loop) endsWithElement(element *value) {
	if current.previous == notFound || element == nil || !element.isScalar() || element.mayBeAbsent() {
		return
	}

	if slot := &current.slots[current.previous]; element.term.Sort == slot.state.Sort {
		slot.next = element.term
	}
}

// lastElement says behind a loop over an array that the element of the last iteration is the last
// one of the array.
func (prover *prover) lastElement(current *loop, iterated *arrayHandle) {
	if current.previous == notFound {
		return
	}

	slot := &current.slots[current.previous]
	if slot.next.Text == slot.state.Text {
		return
	}

	last := indexOfTerm(smt.Arithmetic(settings.Subtraction, *current.count, smt.Number(firstLength)), "the last index")

	element := prover.indexReadIn(prover.snapshotOf(iterated), iterated.label, last, iterationName(current.node))
	if element.isScalar() && element.term.Sort == slot.state.Sort {
		prover.assume([]smt.Term{
			smt.Or(current.hasNoIteration(), smt.Equal(slot.state, element.term)),
		}, iterated.label+"[]: the element of the last iteration")
	}
}

// hasNoIteration is whether no iteration came before the state of a loop.
func (current *loop) hasNoIteration() smt.Term {
	return smt.Compare(settings.LessOrEqual, *current.count, smt.Number(settings.Zero))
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

// numbersIn are the first numbers that the code of a loop names: a number often stays below or
// above one of them.
func numbersIn(code *shimast.Node) []namedNumber {
	var named []namedNumber

	visitAll(code, func(node *shimast.Node) {
		if node.Kind != shimast.KindNumericLiteral || len(named) == settings.MaximumLoopNumbers {
			return
		}

		found, isRead := numberOf(node)
		if isRead && !slices.ContainsFunc(named, func(other namedNumber) bool { return other.text == found.text }) {
			named = append(named, found)
		}
	})

	return named
}

// numberOf is the number that a literal and a minus sign in front of it name.
func numberOf(literal *shimast.Node) (namedNumber, bool) {
	number, parseError := parseNumericLiteral(literal.Text())
	if parent := literal.Parent; parent.Kind == shimast.KindPrefixUnaryExpression &&
		parent.AsPrefixUnaryExpression().Operator == shimast.KindMinusToken {
		return namedNumber{
			text: settings.Subtraction + literal.Text(), term: smt.Number(-number),
		}, parseError == nil
	}

	return namedNumber{text: literal.Text(), term: smt.Number(number)}, parseError == nil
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

	others = append(others, numbersIn(current.node)...)

	if current.length != nil {
		others = append(others, namedNumber{text: "the length of the array", term: *current.length})
	}

	candidates := current.elementCandidates()

	for index, number := range numbers {
		candidates = append(
			candidates,
			candidate{element: nil, term: smt.IsInteger(number.term), text: number.text + " is an integer"},
		)

		compared := slices.Concat(numbers[index+singleArgument:], others, current.steppedNumbers(&slots[index]))
		for _, other := range compared {
			candidates = append(candidates, number.comparedWith(other)...)
		}
	}

	return candidates
}

// steppedNumbers are the first value of a number of a loop with the number of iterations added
// or taken away: what goes up or down by one in every iteration has them.
func (current *loop) steppedNumbers(slot *loopSlot) []namedNumber {
	if current.count == nil || slot.state.Text == current.count.Text {
		return nil
	}

	// From 0 on, both are the number of iterations itself, which is compared anyway, and the
	// negative of it. z3 would calculate a sum and a difference for every candidate.
	if slot.initial.Text == smt.Number(settings.Zero).Text {
		return []namedNumber{{text: "the negative number of iterations", term: smt.Negate(*current.count)}}
	}

	stepped := make([]namedNumber, settings.EmptyLength, len([]string{addition, settings.Subtraction}))

	for _, operator := range []string{addition, settings.Subtraction} {
		stepped = append(stepped, namedNumber{
			text: slot.label + " before the loop " + operator + " the number of iterations",
			term: smt.Arithmetic(operator, slot.initial, *current.count),
		})
	}

	return stepped
}

// elementCandidates say that a variable has the element of the iteration before.
func (current *loop) elementCandidates() []candidate {
	if current.previous == notFound {
		return nil
	}

	var candidates []candidate

	previous := &current.slots[current.previous]

	for index := range current.slots {
		if slot := &current.slots[index]; !slot.isElement && slot.state.Sort == previous.state.Sort {
			candidates = append(candidates, candidate{
				element: nil,
				term:    smt.Or(current.hasNoIteration(), smt.Equal(slot.state, previous.state)),
				text:    slot.label + " is " + previous.label,
			})
		}
	}

	return candidates
}

// namedNumber is a number and what a message calls it.
type namedNumber struct {
	text string
	term smt.Term
}

// comparedWith are the candidates that compare a number with another one. Two that are equal
// keep both, so a candidate that says it again would only make the question larger.
func (number namedNumber) comparedWith(other namedNumber) []candidate {
	operators := []string{settings.LessOrEqual, settings.GreaterOrEqual}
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
