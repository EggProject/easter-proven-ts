package analyze

import (
	"math"
	"slices"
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

// splitResult is what an array that holds the parts of a split text keeps when
// it changes or is copied.
type splitResult struct {
	// hasGroup says that the pattern has a group. A group that takes no part in
	// the match is undefined in the result, although the declared type of a part
	// is string.
	hasGroup bool
}

// withGroup is an element of an array that holds the parts of a split text: it
// can be undefined when the pattern has a group.
func (prover *prover) withGroup(element value, result *splitResult, label string) value {
	if result == nil || !result.hasGroup || element.mayBeAbsent() {
		return element
	}

	return element.withAbsent(
		prover.opaqueValue(smt.Boolean, label+" === undefined (a group of the pattern)").term,
	)
}

// groupsOf is the result of split whose parts can be groups in an array, or nil
// for an array without such parts.
func groupsOf(handle *arrayHandle) *splitResult {
	if handle.split == nil || !handle.split.hasGroup {
		return nil
	}

	return handle.split
}

// keepGroups makes the elements in a snapshot of an array that holds the parts of a split text
// possibly undefined, whatever its type says.
func (prover *prover) keepGroups(handle *arrayHandle, snapshot *arraySnapshot) {
	if handle.split == nil || snapshot.element == nil {
		return
	}

	elementOf, result := snapshot.element, handle.split
	snapshot.element = func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
		element, facts := elementOf(node, label, exists)

		return prover.withGroup(element, result, label), facts
	}
}

// split is text.split(separator, limit): the parts of the text between the
// separators, at most as many as the limit says. The result is empty only when
// the text and the separator are, or for a limit of 0 (ECMAScript,
// String.prototype.split).
func (prover *prover) split(call *textCallee) value {
	if known, found := prover.knownSplit(call); found {
		return known
	}

	label := nodeText(prover.file, call.node)
	limit, limitKnown := call.partsLimit()
	separator, isText := call.argument(settings.FirstArgument, smt.String)

	length := prover.opaqueValue(smt.Float, label+".length (known only by its facts)").term
	unknownLength := &prover.opaque[len(prover.opaque)-singleArgument]
	prover.observe = append(prover.observe, smt.Observed{Label: label + lengthSuffix, Term: length})

	facts := []smt.Term{lengthFact(length)}

	var partAt func(position int) (value, []smt.Term, bool)

	if limitKnown {
		facts = append(facts, prover.partsFacts(call, length, limit)...)
		unknownLength.witness = call.partsWitness(length, limit)

		if isText && separator.IsTextLiteral() && separator.Text != smt.StringLiteral("").Text {
			parts := &textParts{
				prover: prover, call: call, witness: unknownLength.witness, length: length, separator: separator,
				rests: []smt.Term{call.text}, exists: []smt.Term{smt.Not(call.absent)}, limit: limit,
			}
			partAt = parts.at
		}
	}

	prover.assume(facts, label+".length: the number of parts of a text")

	hasGroup := prover.analyzer.hasCapturingSeparator(call.node)
	if hasGroup {
		partAt = func(position int) (value, []smt.Term, bool) { return prover.beforeGroups(label, position) }
	}

	return prover.arrayOfParts(label, length, &splitResult{hasGroup: hasGroup}, partAt)
}

// knownSplit is the result of split where every part is known: for a text and a
// separator that are literals, and for the empty separator.
func (prover *prover) knownSplit(call *textCallee) (value, bool) {
	label := nodeText(prover.file, call.node)
	limit, limitKnown := call.partsLimit()
	separator, isText := call.argument(settings.FirstArgument, smt.String)

	switch {
	case !limitKnown || !isText || !separator.IsTextLiteral() || call.absent.Text != settings.FalseText:
		return unknownValue(), false
	case call.text.IsTextLiteral():
		return prover.arrayOfTexts(label, smt.SplitLiteral(call.text, separator), limit), true
	case separator.Text == smt.StringLiteral("").Text:
		return prover.arrayOfUnits(label, call.text, limit), true
	default:
		return unknownValue(), false
	}
}

// arrayOfTexts is the result of split for a text and a separator that are known:
// an array of texts, at most as many as the limit says.
func (prover *prover) arrayOfTexts(label string, texts []smt.Term, limit float64) value {
	parts := make([]arrayPart, settings.EmptyLength, len(texts))
	for _, text := range texts[:int(math.Min(limit, float64(len(texts))))] {
		parts = append(parts, arrayPart{
			spread: nil, copied: nil, value: scalarValue(text), epoch: prover.epoch,
		})
	}

	return arrayOf(&arrayHandle{
		element: nil, given: nil, label: label, mutable: false, isInner: false, undecided: "",
		epoch: prover.epoch, fresh: true,
		identity: madeIdentity(),
		split:    &splitResult{hasGroup: false},
		snapshot: &arraySnapshot{
			literal: true, parts: parts, taken: nil, length: smt.Number(float64(len(parts))), element: nil,
			indexed: map[int]value{}, quantified: nil, instantiating: false, read: nil, at: nil,
		},
	})
}

// arrayOfUnits is the result of split for the empty separator: the code units of
// the text, at most as many as the limit says.
func (prover *prover) arrayOfUnits(label string, text smt.Term, limit float64) value {
	most := smt.Number(limit)
	length := prover.lengthOfText(text, label)
	count := smt.IfThenElse(smt.Compare(settings.LessOrEqual, length, most), length, most)
	unitAt := func(position int) (value, []smt.Term, bool) {
		end := float64(position + firstLength)

		return scalarValue(smt.Slice(text, float64(position), &end)), nil, true
	}

	return prover.arrayOfParts(label, count, &splitResult{hasGroup: false}, unitAt)
}

// arrayOfParts is an array of parts of a split text whose content is not known,
// apart from the parts that partAt gives when it is not nil.
func (prover *prover) arrayOfParts(
	label string, length smt.Term, result *splitResult, partAt func(position int) (value, []smt.Term, bool),
) value {
	handle := &arrayHandle{
		element: nil, given: nil, label: label, mutable: false, isInner: false, undecided: "",
		epoch: prover.epoch, fresh: true,
		identity: madeIdentity(),
		split:    result,
		snapshot: &arraySnapshot{
			length:  length,
			element: prover.partOfText,
			indexed: map[int]value{}, parts: nil, taken: nil, quantified: nil, instantiating: false, read: nil,
			at: partAt, literal: false,
		},
	}
	prover.keepGroups(handle, handle.snapshot)

	return arrayOf(handle)
}

// isSplitByObject reports whether a call is text.split(separator) of the
// standard library with a separator that can be a regular expression the prover
// does not read. A group of it that takes no part in the match gives undefined
// (ECMAScript, RegExp.prototype [ @@split ]), although the declared type of a
// part is string.
func (prover *prover) isSplitByObject(node *shimast.Node) bool {
	name := accessedName(skipOuter(node.Expression()))
	if name == nil || len(node.Arguments()) == settings.EmptyLength {
		return false
	}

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

// isSplitByCharacters reports whether the separator of split is a pattern that
// cannot match the empty text, so that an empty text has one part, itself.
func (prover *prover) isSplitByCharacters(split *shimast.Node) bool {
	if len(split.Arguments()) == settings.EmptyLength {
		return false
	}

	pattern := prover.analyzer.regularExpression(split.Arguments()[settings.FirstArgument])

	return pattern != nil && matchesNoEmptyText(pattern.Text())
}

// partsFacts are the facts about the number of parts, which hold only for a text
// that is present.
func (prover *prover) partsFacts(call *textCallee, length smt.Term, limit float64) []smt.Term {
	present := smt.Not(call.absent)

	if limit == shortestLength {
		return []smt.Term{implies(present, hasParts(length, shortestLength))}
	}

	hasPart := smt.Compare(settings.GreaterOrEqual, length, smt.Number(firstLength))
	facts := []smt.Term{implies(smt.And(present, smt.IsNotEmpty(call.text)), hasPart)}

	if prover.isSplitByCharacters(call.node) {
		facts = []smt.Term{implies(present, hasPart)}
	}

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

// beforeGroups is the first part of a text split by a pattern with a group: the
// texts of the groups stand behind it, so it is no group.
func (prover *prover) beforeGroups(label string, position int) (value, []smt.Term, bool) {
	if position != settings.FirstElement {
		return unknownValue(), nil, false
	}

	part, facts := prover.partOfText(nil, label+"[0]", smt.BooleanLiteral(true))

	return part, facts, true
}

// partOfText is a part of a text whose content is not known.
func (prover *prover) partOfText(_ *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
	return prover.opaqueValue(smt.String, label+" (a part of a text)"), nil
}

// resultSplit is the result of split whose parts the result of a call holds, or
// nil. The call is split itself, or a method of an array with such parts
// that returns the array or its elements.
func (prover *prover) resultSplit(node, callee *shimast.Node, receiver value) *splitResult {
	if prover.isSplitByObject(node) {
		return &splitResult{hasGroup: true}
	}

	name := accessedName(callee)
	if name == nil || receiver.array == nil || !prover.analyzer.isGlobalLibrary(name) ||
		!slices.Contains(sameArrayMethods(), name.Text()) && !slices.Contains(elementMethods(), name.Text()) {
		return nil
	}

	return receiver.array.split
}

// withSplit is the result of a call as an array that holds the parts of a split
// text, or the result itself when there are none.
func (prover *prover) withSplit(result value, parts *splitResult) value {
	if result.array != nil && parts != nil {
		result.array.split = parts
		prover.keepGroups(result.array, result.array.snapshot)
	}

	return result
}

// chosen is the unknown value of an expression that gives one of two values. An
// array can hold the parts of a split text when one of the two does.
func (prover *prover) chosen(node *shimast.Node, first, second value) value {
	label := nodeText(prover.file, node)
	if holdsGroups(first) {
		return prover.partsOrOpaque(node, first, label)
	}

	if first.isScalar() && second.isScalar() && first.term.Sort == second.term.Sort {
		return prover.opaqueValue(first.term.Sort, label)
	}

	read := prover.partsOrOpaque(node, second, label)

	if first.isUnchecked() {
		return prover.doubted(read, label)
	}

	return prover.doubtedBy(second, read, label)
}

// destructured is the unknown value that a target of a pattern takes from the
// value stored. A rest of the parts of a split text holds such parts too.
func (prover *prover) destructured(target *shimast.Node, stored value) value {
	label := nodeText(prover.file, target) + " (destructured)"

	return prover.doubtedBy(
		stored,
		prover.maybeLeftOut(target, prover.partsOrOpaque(target, stored, label), label),
		label,
	)
}

// partsOrOpaque is an unknown value of the type of node: an array with groups
// when source holds some and node is no number, text or boolean.
func (prover *prover) partsOrOpaque(node *shimast.Node, source value, label string) value {
	if _, isScalar := prover.analyzer.sortOfType(node); !isScalar && holdsGroups(source) {
		return prover.partsWithGroups(label)
	}

	return prover.opaqueOf(node, label)
}

// holdsGroups reports whether a value is an array with the parts of a text split
// by a pattern with a group.
func holdsGroups(current value) bool {
	return current.array != nil && groupsOf(current.array) != nil
}

// partsWithGroups is an array about which only this is known, that a part of it
// can be a group and so undefined.
func (prover *prover) partsWithGroups(label string) value {
	length := prover.opaqueValue(smt.Float, label+lengthSuffix).term
	prover.assume([]smt.Term{lengthFact(length)}, label+".length: the length of an array")

	return prover.arrayOfParts(label, length, &splitResult{hasGroup: true}, nil)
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
