package analyze

import (
	"math"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// partsOfSeparator is the number of parts of a text that is the separator
// itself: two empty ones.
const partsOfSeparator = 2

// splitMethod is the method of a text whose result textParts describes.
const splitMethod = "split"

// textParts is the result of text.split(separator, limit).
type textParts struct {
	prover *prover
	call   *textCallee
	// witness is the witness of the length, which grows with the parts read.
	witness *smt.Term
	length  smt.Term
	// separator is a text that is known and not empty.
	separator smt.Term
	// rests are the text from the start of each part on, for the parts read so
	// far and the ones before them, and exists says that there is such a part.
	rests  []smt.Term
	exists []smt.Term
	// limit is the largest number of parts.
	limit float64
}

// split is text.split(separator, limit): the parts of the text between the
// separators, at most as many as the limit says. The result is empty only when
// the text and the separator are, or for a limit of 0 (ECMAScript,
// String.prototype.split).
func (prover *prover) split(call *textCallee) value {
	label := nodeText(prover.file, call.node)
	length := prover.opaqueValue(smt.Float, label+".length (known only by its facts)").term
	unknownLength := &prover.opaque[len(prover.opaque)-singleArgument]
	prover.observe = append(prover.observe, smt.Observed{Label: label + ".length", Term: length})

	facts := []smt.Term{lengthFact(length)}

	var partAt func(position int) (value, []smt.Term, bool)

	limit, limitKnown := call.partsLimit()
	if limitKnown {
		facts = append(facts, call.partsFacts(length, limit)...)
		unknownLength.witness = call.partsWitness(length, limit)

		separator, isText := call.argument(settings.FirstArgument, smt.String)
		if isText && separator.IsTextLiteral() && separator.Text != smt.StringLiteral("").Text {
			parts := &textParts{
				prover: prover, call: call, witness: unknownLength.witness, length: length, separator: separator,
				rests: []smt.Term{call.text}, exists: []smt.Term{smt.Not(call.absent)}, limit: limit,
			}
			partAt = parts.at
		}
	}

	prover.assume(facts, label+".length: the number of parts of a text")

	return arrayOf(&arrayHandle{
		element: nil, label: label, mutable: false, epoch: prover.epoch, fresh: true, identity: newIdentity(),
		snapshot: &arraySnapshot{
			length:  length,
			element: prover.partOfText(call.node),
			indexed: map[int]value{}, parts: nil, quantified: nil, read: nil, at: partAt, literal: false,
		},
	})
}

// isSplitByObject reports whether a call is text.split(separator) of the
// standard library with a separator that can be a regular expression the prover
// does not read. A group of it that takes no part in the match gives undefined
// (ECMAScript, RegExp.prototype [ @@split ]), although the declared type of a
// part is string.
func (prover *prover) isSplitByObject(node *shimast.Node) bool {
	callee := skipOuter(node.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || len(node.Arguments()) == settings.EmptyLength {
		return false
	}

	name := callee.AsPropertyAccessExpression().Name()
	sort, found := prover.analyzer.sortOfType(node.Arguments()[settings.FirstArgument])

	return name.Text() == splitMethod && prover.analyzer.isGlobalLibrary(name) && (!found || sort != smt.String)
}

// partsLimit is the limit of split when it is known: without the argument no
// array is longer. Any other number than an integer of 32 bits is converted
// (ECMAScript, ToUint32), and the prover does not follow that.
func (call *textCallee) partsLimit() (float64, bool) {
	if len(call.arguments) <= settings.SecondArgument {
		return longestLength, true
	}

	limit, known := call.literal(settings.SecondArgument)

	return limit, known && limit == math.Trunc(limit) && limit >= shortestLength && limit <= longestLength
}

// partsFacts are the facts about the number of parts, which hold only for a text
// that is present.
func (call *textCallee) partsFacts(length smt.Term, limit float64) []smt.Term {
	present := smt.Not(call.absent)

	if limit == shortestLength {
		return []smt.Term{implies(present, hasParts(length, shortestLength))}
	}

	hasPart := smt.Compare(settings.GreaterOrEqual, length, smt.Number(firstLength))
	facts := []smt.Term{implies(smt.And(present, smt.IsNotEmpty(call.text)), hasPart)}

	if limit < longestLength {
		facts = append(facts, implies(present, smt.Compare(settings.LessOrEqual, length, smt.Number(limit))))
	}

	if separator, isText := call.argument(settings.FirstArgument, smt.String); isText {
		facts = append(facts, implies(smt.And(present, smt.IsNotEmpty(separator)), hasPart))
	}

	return facts
}

// hasParts reports whether a text has a number of parts.
func hasParts(length smt.Term, count float64) smt.Term {
	return smt.Compare("===", length, smt.Number(count))
}

// partsWitness is a condition under which the length is the number of parts, or
// nil without one: no part for a limit of 0, one part without a separator in the
// text, one more than there are separators in a text of nothing else, and no part
// of an empty text that an empty separator splits.
func (call *textCallee) partsWitness(length smt.Term, limit float64) *smt.Term {
	present := smt.Not(call.absent)
	if limit == shortestLength {
		return &present
	}

	separator, isText := call.argument(settings.FirstArgument, smt.String)
	if !isText {
		return nil
	}

	cases := []smt.Term{
		smt.And(smt.Not(smt.Holds(call.text, separator)), hasParts(length, firstLength)),
	}
	separators := separator

	for count := partsOfSeparator; count <= settings.LongestSplit; count++ {
		cases = append(cases, smt.And(
			smt.Equal(call.text, separators),
			hasParts(length, math.Min(float64(count), limit)),
		))
		separators = smt.Concatenate(separators, separator)
	}

	empty := smt.StringLiteral("")
	witness := smt.And(present, smt.Or(
		smt.And(smt.IsNotEmpty(separator), smt.Or(cases...)),
		smt.And(smt.Equal(call.text, empty), smt.Equal(separator, empty), hasParts(length, shortestLength)),
	))

	return &witness
}

// at is the part at a position: the text from its start to the next separator.
// The parts before it are read with it, because each one starts behind the
// separator that ends the one before.
func (parts *textParts) at(position int) (value, []smt.Term, bool) {
	if position >= settings.LongestSplit || float64(position) >= parts.limit {
		return unknownValue(), nil, false
	}

	for len(parts.rests) <= position {
		parts.readNext()
	}

	return scalarValue(smt.Before(parts.rests[position], parts.separator)), nil, true
}

// readNext adds the part behind the last one read, which exists when a separator
// ends that one.
func (parts *textParts) readNext() {
	last := len(parts.rests) - singleArgument
	next := parts.prover.freshVariable(smt.String)
	exists := smt.And(parts.exists[last], smt.Holds(parts.rests[last], parts.separator))
	hasNext := smt.Compare(settings.GreaterThan, parts.length, smt.Number(float64(len(parts.rests))))

	parts.prover.assume([]smt.Term{
		smt.Equal(next, smt.Behind(parts.rests[last], parts.separator)),
		implies(smt.Not(parts.call.absent), smt.Equal(hasNext, exists)),
	}, nodeText(parts.prover.file, parts.call.node)+": the text behind a separator")

	parts.rests = append(parts.rests, next)
	parts.exists = append(parts.exists, exists)

	// The number of parts is known when the part that was added is the last one.
	isLast := smt.Not(smt.Holds(next, parts.separator))
	if float64(len(parts.rests)) == parts.limit {
		isLast = smt.BooleanLiteral(true)
	}

	*parts.witness = smt.Or(*parts.witness, smt.And(
		exists, isLast, hasParts(parts.length, float64(len(parts.rests))),
	))
}

// partOfText is a part of a text whose content is not known. With a group in the
// pattern it can be undefined: that is what a group gives that takes no part in
// the match.
func (prover *prover) partOfText(node *shimast.Node) func(*shimast.Node, string, smt.Term) (value, []smt.Term) {
	hasGroup := prover.analyzer.hasCapturingSeparator(node)

	return func(_ *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
		part := prover.opaqueValue(smt.String, label+" (a part of a text)")

		if hasGroup {
			absent := prover.opaqueValue(smt.Boolean, label+" === undefined (a group of the pattern)").term
			part.absent = &absent
		}

		return part, nil
	}
}

// hasCapturingSeparator reports whether the pattern a text is split by can have
// a capturing group, whose text split puts between the parts. Every opening
// parenthesis counts but one that starts "(?" without a name.
func (analyzer *Analyzer) hasCapturingSeparator(node *shimast.Node) bool {
	const group, special, name = "(", "(?", "(?<"

	if len(node.Arguments()) == settings.EmptyLength {
		return false
	}

	pattern := analyzer.regularExpression(node.Arguments()[settings.FirstArgument])
	if pattern == nil {
		return false
	}

	groups := strings.Count(pattern.Text(), group)
	unnamed := strings.Count(pattern.Text(), special) - strings.Count(pattern.Text(), name)

	return groups > unnamed
}
