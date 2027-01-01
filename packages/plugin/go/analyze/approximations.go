package analyze

import (
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// textLength is the length of a text that is no constant: a number with the
// facts of every length, tied to the text at the thresholds the function
// compares it with, and exactly by a definition. z3 needs far more steps for
// the definition, which mixes integers and doubles, so it is used only where
// the facts do not prove the goal.
type textLength struct {
	thresholds map[float64]bool
	// facts are the positions of the hypotheses about the length.
	facts  []int
	text   smt.Term
	number smt.Term
}

// nonEmptyLength is the length of the shortest text that is not empty.
const nonEmptyLength = 1

// approximated is the result of an operation the prover describes instead of
// giving it a term. The same operation on the same operands has one result.
func (prover *prover) approximated(
	node *shimast.Node,
	operation string,
	operands []smt.Term,
	describe func(result smt.Term) smt.Approximation,
) value {
	parts := make([]string, settings.EmptyLength, len(operands))
	for _, operand := range operands {
		parts = append(parts, operand.Text)
	}

	key := operation + settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis
	if known, found := prover.results[key]; found {
		return known
	}

	what := nodeText(prover.file, node) + " (known only by its facts)"
	result := prover.opaqueValue(smt.Float, what)
	description := describe(result.term)
	prover.opaque[len(prover.opaque)-singleArgument].witness = &description.Witness
	prover.assume(description.Facts, nodeText(prover.file, node)+": the facts of "+operation)
	prover.results[key] = result

	return result
}

// described is a value the prover does not analyse, of which some facts are
// known. A disproof that depends on it is CP200.
func (prover *prover) described(
	node *shimast.Node,
	sort smt.Sort,
	reason string,
	facts func(result smt.Term) []smt.Term,
) value {
	text := nodeText(prover.file, node)
	result := prover.opaqueValue(sort, text+" ("+reason+")")
	prover.assume(facts(result.term), text+": "+reason)

	return result
}

// lengthOfText is the length of a text as a number.
func (prover *prover) lengthOfText(text smt.Term, label string) smt.Term {
	constants := map[string]bool{}
	addConstants(constants, text)

	if len(constants) == settings.EmptyLength {
		return smt.Length(text)
	}

	if known := prover.knownLength(text); known.Text != "" {
		return known
	}

	length := &textLength{
		text: text, number: prover.freshVariable(smt.Float), thresholds: map[float64]bool{}, facts: nil,
	}
	prover.lengths = append(prover.lengths, length)
	first := len(prover.hypotheses)
	prover.assume([]smt.Term{textLengthFact(length.number)}, label+": the length of a text")
	prover.define(smt.LengthAtMost(text, smt.LongestText))
	prover.define(smt.Equal(length.number, smt.Length(text)))
	length.addFacts(first, len(prover.hypotheses))
	prover.addThreshold(length, nonEmptyLength)

	return length.number
}

// knownLength is the constant that lengthOfText gave the length of a text, or a term without a text.
func (prover *prover) knownLength(text smt.Term) smt.Term {
	for _, known := range prover.lengths {
		if known.text.Text == text.Text {
			return known.number
		}
	}

	var unknown smt.Term

	return unknown
}

// textLengthFact is what the length of every text satisfies: an integer from +0
// to 2^53 - 1.
func textLengthFact(length smt.Term) smt.Term {
	return smt.And(
		smt.IsSafeInteger(length),
		smt.Not(smt.IsNegative(length)),
	)
}

// define adds a fact that costs z3 many steps: decide leaves it out first.
func (prover *prover) define(definition smt.Term) {
	prover.definitions[len(prover.hypotheses)] = true
	prover.hypotheses = append(prover.hypotheses, definition)
}

// addThreshold ties the length of a text to a number it is compared with.
func (prover *prover) addThreshold(length *textLength, threshold float64) {
	if length.thresholds[threshold] {
		return
	}

	length.thresholds[threshold] = true
	first := len(prover.hypotheses)
	prover.hypotheses = append(prover.hypotheses, smt.LengthThreshold(length.text, length.number, threshold)...)
	length.addFacts(first, len(prover.hypotheses))
}

// addFacts records the hypotheses from first to before end as facts about the
// length.
func (length *textLength) addFacts(first, end int) {
	for position := first; position < end; position++ {
		length.facts = append(length.facts, position)
	}
}

// isOlderThan reports whether a length is that of a text the program had before
// a loop, so that it is the same in every iteration.
func (length *textLength) isOlderThan(current *loop) bool {
	return mentionsOnly(length.text, current.stateStart)
}

// compareLengths ties the length of a text to a literal it is compared with.
func (prover *prover) compareLengths(left, right smt.Term) {
	if _, literal := left.NumberLiteral(); literal {
		left, right = right, left
	}

	threshold, literal := right.NumberLiteral()
	if !literal {
		return
	}

	left = prover.whilePresent(left)

	for _, length := range prover.lengths {
		if length.number.Text == left.Text {
			prover.addThreshold(length, threshold)
		}
	}
}

// textOf is the text ToString gives a value in a template or beside a text, and
// false for a value whose conversion can run code of the program.
func (prover *prover) textOf(node *shimast.Node, current value) (smt.Term, bool) {
	var none smt.Term

	if isUndefined(current) {
		return smt.StringLiteral(undefinedText), true
	}

	if !current.isScalar() {
		return none, false
	}

	text := current.term

	switch current.term.Sort {
	case smt.Boolean:
		text = smt.IfThenElse(current.term, smt.StringLiteral(settings.TrueText), smt.StringLiteral(settings.FalseText))
	case smt.Float:
		text = prover.textOfNumber(node, current.term)
	default:
		// A text is its own text.
	}

	if current.mayBeAbsent() {
		text = smt.IfThenElse(*current.absent, smt.StringLiteral(undefinedText), text)
	}

	return text, true
}

// textOfNumber is a number as text, which is never empty (ECMAScript,
// Number::toString). The text of 0 and of -0 is "0".
func (prover *prover) textOfNumber(node *shimast.Node, number smt.Term) smt.Term {
	key := "text(" + number.Text + settings.CloseParenthesis
	if known, found := prover.results[key]; found {
		return known.term
	}

	result := prover.opaqueValue(smt.String, nodeText(prover.file, node)+" as text (known only by its facts)")
	witness := smt.And(
		smt.Compare("===", number, smt.Number(settings.Zero)),
		smt.Equal(result.term, smt.StringLiteral(strconv.Itoa(settings.Zero))),
	)
	prover.opaque[len(prover.opaque)-singleArgument].witness = &witness
	prover.assume([]smt.Term{smt.IsNotEmpty(result.term)}, nodeText(prover.file, node)+" as text: never empty")
	prover.results[key] = result

	return result.term
}
