package smt

import (
	"math"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// LongestText is the largest length of a text in ECMAScript, 2^53 - 1.
const LongestText = LargestSafeInteger

// characterRange is a range of UTF-16 code units, both ends included.
type characterRange struct {
	first rune
	last  rune
}

// whiteSpace lists the code units that String.prototype.trim removes: the
// WhiteSpace and the LineTerminator characters of ECMAScript, all of them one
// unit (TestWhiteSpaceMatchesNode).
func whiteSpace() []characterRange {
	return []characterRange{
		{first: '\u0009', last: '\u000d'},
		{first: '\u0020', last: '\u0020'},
		{first: '\u00a0', last: '\u00a0'},
		{first: '\u1680', last: '\u1680'},
		{first: '\u2000', last: '\u200a'},
		{first: '\u2028', last: '\u2029'},
		{first: '\u202f', last: '\u202f'},
		{first: '\u205f', last: '\u205f'},
		{first: '\u3000', last: '\u3000'},
		{first: '\ufeff', last: '\ufeff'},
	}
}

// textLength is the length of a text as an integer of SMT-LIB2.
func textLength(text Term) string { return "(str.len " + text.Text + settings.CloseParenthesis }

// LengthAtMost says that a text has at most the number of code units given.
func LengthAtMost(text Term, longest float64) Term {
	limit, _ := integerLiteral(longest)

	return term("(<= "+textLength(text)+settings.Space+limit+settings.CloseParenthesis, Boolean)
}

// NotShorter says that a text has at least as many code units as another one.
func NotShorter(text, other Term) Term {
	return term("(>= "+textLength(text)+settings.Space+textLength(other)+settings.CloseParenthesis, Boolean)
}

// IsNotEmpty says that a text has at least one code unit.
func IsNotEmpty(text Term) Term {
	return Compare(settings.GreaterThan, Length(text), Number(settings.EmptyLength))
}

// LengthThreshold says that length, the number of code units of a text, is on
// the same side of a threshold as the integer z3 computes. Next to Length,
// which converts the integer to a double, it is only a part of the truth, but
// one that costs z3 little.
func LengthThreshold(text, length Term, threshold float64) []Term {
	limit := Number(threshold)
	exact := Length(text)

	return []Term{
		same(Compare(settings.LessThan, exact, limit), Compare(settings.LessThan, length, limit)),
		same(Compare(settings.LessOrEqual, exact, limit), Compare(settings.LessOrEqual, length, limit)),
	}
}

// WithLength is a term in which the length of a text stands in place of the
// constant for it. z3 compares a length with a number that is known in few
// steps, so the comparisons with the thresholds are replaced as a whole.
func WithLength(current, length, text Term, thresholds []float64) Term {
	exact := Length(text)

	for _, threshold := range thresholds {
		limit := Number(threshold)

		for _, operator := range orderOperators() {
			current = Replace(current, Compare(operator, length, limit), Compare(operator, exact, limit))
			current = Replace(current, Compare(operator, limit, length), Compare(operator, limit, exact))
		}
	}

	return Substitute(current, map[string]Term{length.Text: exact})
}

// orderOperators are the operators that compare the order of two numbers.
func orderOperators() []string {
	return []string{settings.LessThan, settings.LessOrEqual, settings.GreaterThan, settings.GreaterOrEqual}
}

// Slice is String.prototype.slice for bounds that are known; without an end it
// runs to the end of the text. str.substr gives the empty text for a start
// behind the text and for a length that is not positive, and shortens a length
// that is too large, exactly as slice does.
func Slice(text Term, start float64, end *float64) Term {
	from := clampedIndex(text, start)

	until := textLength(text)
	if end != nil {
		until = clampedIndex(text, *end)
	}

	return substring(text.Text, from, difference(until, from))
}

// textStart is the position of the first unit of a text.
const textStart = "0"

// substring is the part of a text from a position on with a length at most.
func substring(text, from, length string) Term {
	call := strings.Join([]string{"(str.substr", text, from, length}, settings.Space)

	return term(call+settings.CloseParenthesis, String)
}

// difference is the difference of two integers.
func difference(left, right string) string {
	return "(- " + left + settings.Space + right + settings.CloseParenthesis
}

// clampedIndex is ToClampedIndex of ECMAScript for a known index: a negative
// one counts from the end of the text, and stops at its start. An index behind
// the end stays, because str.substr accepts it.
func clampedIndex(text Term, index float64) string {
	if math.IsNaN(index) {
		index = settings.Zero
	}

	index = math.Max(math.Min(math.Trunc(index), LongestText), -LongestText)
	if index >= settings.Zero {
		position, _ := integerLiteral(math.Abs(index))

		return position
	}

	distance, _ := integerLiteral(-index)
	length := textLength(text)

	return "(ite (< " + length + settings.Space + distance + ") " + textStart + settings.Space +
		difference(length, distance) + settings.CloseParenthesis
}

// Trimmed describes the result of String.prototype.trim: the text is white
// space, then the result, then white space, and the result neither starts nor
// ends with white space. There is exactly one such result, so this is no
// approximation.
func Trimmed(text, before, result, after Term) []Term {
	units := make([]string, settings.EmptyLength, len(whiteSpace()))
	for _, unit := range whiteSpace() {
		units = append(units, "(re.range "+StringLiteral(string(unit.first)).Text+settings.Space+
			StringLiteral(string(unit.last)).Text+settings.CloseParenthesis)
	}

	unit := "(re.union " + strings.Join(units, settings.Space) + settings.CloseParenthesis
	matches := func(text, pattern string) Term {
		return term("(str.in_re "+text+settings.Space+pattern+settings.CloseParenthesis, Boolean)
	}
	onlySpace := func(part Term) Term { return matches(part.Text, "(re.* "+unit+settings.CloseParenthesis) }
	isSpace := func(position string) Term {
		return matches("(str.at "+result.Text+settings.Space+position+settings.CloseParenthesis, unit)
	}

	return []Term{
		Equal(text, apply(String, "str.++", before, result, after)),
		onlySpace(before),
		onlySpace(after),
		Or(
			Equal(result, StringLiteral("")),
			And(Not(isSpace(textStart)), Not(isSpace(difference(textLength(result), "1")))),
		),
	}
}

// PaddedStart is String.prototype.padStart for a length and a filler that are
// known: the filler, repeated and cut to the missing length, then the text. A
// filler that is not empty has at least one unit, so repeating it length times
// is always enough.
func PaddedStart(text Term, length int, filler Term) Term {
	if length <= settings.EmptyLength || filler.Text == StringLiteral("").Text {
		return text
	}

	repeated := filler.Text
	if length > singleTerm {
		repeated = "(str.++" + strings.Repeat(settings.Space+filler.Text, length) + settings.CloseParenthesis
	}

	limit, _ := integerLiteral(float64(length))
	padding := substring(repeated, textStart, difference(limit, textLength(text)))

	return Concatenate(padding, text)
}

// IsTextLiteral reports whether a term is a text that is known.
func (term *Term) IsTextLiteral() bool {
	return term.Sort == String && strings.HasPrefix(term.Text, settings.QuotationMark)
}

// Holds says that a text contains another one.
func Holds(text, part Term) Term { return apply(Boolean, "str.contains", text, part) }

// Before is the part of a text before the first occurrence of another one, or
// the whole text without one: the first element of String.prototype.split for a
// separator that is not empty.
func Before(text, separator Term) Term {
	position := strings.Join([]string{"(str.indexof", text.Text, separator.Text, textStart}, settings.Space)

	return IfThenElse(
		Holds(text, separator), substring(text.Text, textStart, position+settings.CloseParenthesis), text,
	)
}

// Behind is the part of a text behind the first occurrence of another one: what
// String.prototype.split goes on with.
func Behind(text, separator Term) Term {
	position := strings.Join([]string{"(+ (str.indexof", text.Text, separator.Text, textStart}, settings.Space) +
		settings.CloseParenthesis + settings.Space + textLength(separator) + settings.CloseParenthesis

	return substring(text.Text, position, textLength(text))
}

// ClampedPosition is ToClampedIndex of ECMAScript as a double: the index without
// its fraction, counted from the end of the text when it is negative, and cut to
// the ends of the text. Every number on the way is an integer that a double
// holds, or is far outside of the text.
func ClampedPosition(whole, index Term) Term {
	zeroTerm := Number(settings.Zero)
	truncated := apply(Float, "fp.roundToIntegral RTZ", index)
	fromEnd := Arithmetic("+", whole, truncated)

	return IfThenElse(IsNaN(index), zeroTerm, IfThenElse(
		apply(Boolean, floatLessThan, truncated, zeroTerm),
		IfThenElse(apply(Boolean, floatLessThan, fromEnd, zeroTerm), zeroTerm, fromEnd),
		IfThenElse(apply(Boolean, floatGreaterThan, truncated, whole), whole, truncated),
	))
}

// PositionFacts are facts of a clamped position that cost z3 little: it lies in
// the text, and for an index that is not negative it is not behind the index and
// on the same side of the end of the text, which is an integer.
func PositionFacts(whole, index, position Term) []Term {
	zeroTerm := Number(settings.Zero)

	return []Term{
		apply(Boolean, floatGreaterOrEqual, position, zeroTerm),
		apply(Boolean, floatLessOrEqual, position, whole),
		implies(apply(Boolean, floatGreaterOrEqual, index, zeroTerm), And(
			apply(Boolean, floatLessOrEqual, position, index),
			same(apply(Boolean, floatLessThan, index, whole), apply(Boolean, floatLessThan, position, whole)),
		)),
	}
}

// SliceLength is the length of the part of a text between two positions in it.
func SliceLength(from, until Term) Term {
	return IfThenElse(
		apply(Boolean, floatGreaterThan, until, from), Arithmetic(settings.Subtraction, until, from),
		Number(settings.Zero),
	)
}

// SliceFacts are facts of the length of a part of a text that cost z3 little: it
// is not above the position the part ends at, and the part is empty exactly when
// it ends where it starts or before.
func SliceFacts(from, until, length Term) []Term {
	return []Term{
		apply(Boolean, floatLessOrEqual, length, until),
		same(
			apply(Boolean, floatGreaterThan, until, from),
			apply(Boolean, floatGreaterThan, length, Number(settings.Zero)),
		),
	}
}

// Joined is the concatenation of the parts of a template literal.
func Joined(parts []Term) Term {
	if len(parts) == singleTerm {
		return parts[settings.FirstElement]
	}

	return apply(String, "str.++", parts...)
}
