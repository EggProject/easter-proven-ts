package smt_test

import (
	"encoding/hex"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// operand is a number as a JavaScript source text, as a constant whose value a
// hypothesis states, and as a literal.
type operand struct {
	source   string
	constant smt.Term
	literal  smt.Term
}

const (
	// betweenArguments stands between two arguments of a call in JavaScript.
	betweenArguments = ", "
	// givesResult stands between an expression and its result in the name of a
	// case.
	givesResult = " is "
)

// operands are the numbers at the edges of the operators: zeros, halves, the
// borders of 32 bits, of the safe integers and of the doubles.
func operands(test *testing.T) []operand {
	test.Helper()

	sources := strings.Fields(
		"0 -0 1 -1 0.1 0.5 -1.5 2 3 -10 31 33 255 2147483647 2147483648 -2147483649 4294967296.5 " +
			"9007199254740991 -9007199254740992 1e300 -1.7976931348623157e308 5e-324 NaN Infinity -Infinity",
	)
	numbers := make([]operand, settings.EmptyLength, len(sources))

	for index, source := range sources {
		numbers = append(numbers, operand{
			source:   source,
			constant: smt.Variable("operand"+strconv.Itoa(index), smt.Float),
			literal:  javaScriptNumber(test, source),
		})
	}

	return numbers
}

// matchNode evaluates terms with z3 and their labels with node, and compares
// the values.
func matchNode(test *testing.T, numbers []operand, expressions []smt.Observed) {
	test.Helper()

	declarations := make([]smt.Declaration, settings.EmptyLength, len(numbers))
	hypotheses := make([]smt.Term, settings.EmptyLength, len(numbers))
	sources := make([]string, settings.EmptyLength, len(expressions))

	for _, number := range numbers {
		declarations = append(declarations, smt.Declaration{Name: number.constant.Text, Sort: smt.Float})
		hypotheses = append(hypotheses, smt.Equal(number.constant, number.literal))
	}

	for _, expression := range expressions {
		sources = append(sources, expression.Label)
	}

	want := evaluateInNode(test, sources)

	result := check(test, newSolver(test), &smt.Query{
		Declarations: declarations,
		Hypotheses:   hypotheses,
		Goal:         smt.BooleanLiteral(false),
		Observe:      expressions, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Disproved || len(result.Model) != len(expressions) {
		test.Fatalf(expectedCounterexample, result.Reason)
	}

	for index, value := range result.Model {
		if value.Text != want[index] {
			test.Errorf("%s: z3 %s, node %s", value.Label, value.Text, want[index])
		}
	}
}

// inParentheses is a call or an operand in JavaScript.
func inParentheses(before, source string) string {
	return before + settings.OpenParenthesis + source + settings.CloseParenthesis
}

// binarySource is an operator between two numbers in JavaScript, where the left
// operand of ** needs its parentheses.
func binarySource(operator string, left, right *operand) string {
	return inParentheses("", left.source) + settings.Space + inParentheses(operator+settings.Space, right.source)
}

// pair is the two operands of an operator.
type pair struct{ left, right *operand }

// pairs are all pairs of the numbers.
func pairs(numbers []operand) []pair {
	found := make([]pair, settings.EmptyLength, len(numbers)*len(numbers))

	for left := range numbers {
		for right := range numbers {
			found = append(found, pair{left: &numbers[left], right: &numbers[right]})
		}
	}

	return found
}

func TestBitwiseOperatorsMatchNode(test *testing.T) {
	test.Parallel()

	for _, operator := range []string{"&", "|", "^", "<<", ">>", ">>>"} {
		test.Run(operator, func(test *testing.T) {
			test.Parallel()

			numbers := operands(test)
			operands := pairs(numbers)
			expressions := make([]smt.Observed, settings.EmptyLength, len(operands))

			for _, both := range operands {
				// One operand is a constant and the other one a literal, whose bits
				// the plugin computes itself.
				expressions = append(expressions, smt.Observed{
					Label: binarySource(operator, both.left, both.right),
					Term:  smt.Bitwise(operator, both.left.constant, both.right.literal),
				})
			}

			matchNode(test, numbers, expressions)
		})
	}
}

func TestUnaryNumberOperationsMatchNode(test *testing.T) {
	test.Parallel()

	numbers := operands(test)

	const operations = 6

	expressions := make([]smt.Observed, settings.EmptyLength, operations*len(numbers))

	for _, number := range numbers {
		root, _ := smt.MathCall("sqrt", []smt.Term{number.constant})
		expressions = append(expressions,
			smt.Observed{Label: inParentheses("~", number.source), Term: smt.BitwiseNot(number.constant)},
			smt.Observed{
				Label: inParentheses("~~", number.source), Term: smt.BitwiseNot(smt.BitwiseNot(number.constant)),
			},
			smt.Observed{
				Label: inParentheses("3 >>> ", number.source),
				Term:  smt.Bitwise(">>>", javaScriptNumber(test, "3"), number.constant),
			},
			smt.Observed{Label: inParentheses("-", number.source), Term: smt.Negate(number.constant)},
			smt.Observed{Label: inParentheses("Math.sqrt", number.source), Term: root},
			smt.Observed{
				Label: inParentheses("Number.isSafeInteger", number.source), Term: smt.IsSafeInteger(number.constant),
			},
		)
	}

	matchNode(test, numbers, expressions)
}

// describedOperation is an operation the prover describes by facts and a
// witness, with its JavaScript source.
type describedOperation struct {
	describe func(result smt.Term) smt.Approximation
	source   string
	// isExact says that the witness has to hold for the result of JavaScript, so
	// that a wrong program gets its counterexample.
	isExact bool
}

// hasExactRemainder reports whether the quotient of two numbers is far enough
// below 2^53 for the witness of the remainder.
func hasExactRemainder(left, right *operand) bool {
	const limit = 1 << 52

	dividend, isFinite := left.literal.NumberLiteral()
	divisor, isFiniteToo := right.literal.NumberLiteral()

	return isFinite && isFiniteToo && divisor != settings.Zero && math.Abs(dividend/divisor) < limit
}

// The operators the prover describes.
const (
	remainderOperator = "%"
	powerOperator     = "**"
)

// describedOperators are % or ** on all pairs of the numbers.
func describedOperators(operator string, numbers []operand) []describedOperation {
	describe := smt.Remainder
	if operator == powerOperator {
		describe = smt.Power
	}

	operands := pairs(numbers)
	operations := make([]describedOperation, settings.EmptyLength, len(operands))

	for _, both := range operands {
		operations = append(operations, describedOperation{
			isExact: operator == remainderOperator && hasExactRemainder(both.left, both.right),
			source:  binarySource(operator, both.left, both.right),
			describe: func(result smt.Term) smt.Approximation {
				return describe(both.left.literal, both.right.literal, result)
			},
		})
	}

	return operations
}

// describedLogarithms are a logarithm of Math of the numbers.
func describedLogarithms(name string, numbers []operand) []describedOperation {
	operations := make([]describedOperation, settings.EmptyLength, len(numbers))

	for _, number := range numbers {
		operations = append(operations, describedOperation{
			isExact: false,
			source:  inParentheses("Math."+name, number.source),
			describe: func(result smt.Term) smt.Approximation {
				description, _ := smt.Logarithm(name, number.literal, result)

				return description
			},
		})
	}

	return operations
}

// statement says that the facts hold for the result of node and that a value
// that satisfies the facts and the witness is that result.
func (operation *describedOperation) statement(actual, other smt.Term) smt.Term {
	description := operation.describe(other)
	described := smt.And(append(slices.Clone(description.Facts), description.Witness)...)
	expected := operation.describe(actual)

	statements := append(slices.Clone(expected.Facts), smt.Or(smt.Not(described), smt.Equal(other, actual)))
	if operation.isExact {
		statements = append(statements, expected.Witness)
	}

	return smt.And(statements...)
}

// TestDescribedOperationsMatchNode holds the facts and the witnesses against
// node: every fact is true for the result of node, and a value that satisfies
// the facts and the witness is that result, so that no counterexample is
// reported that JavaScript does not have.
func TestDescribedOperationsMatchNode(test *testing.T) {
	test.Parallel()

	numbers := operands(test)
	described := map[string][]describedOperation{
		remainderOperator: describedOperators(remainderOperator, numbers),
		powerOperator:     describedOperators(powerOperator, numbers),
	}

	for _, name := range []string{"log", "log2", "log10", "log1p"} {
		described[name] = describedLogarithms(name, numbers)
	}

	for name, operations := range described {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			matchDescriptions(test, operations)
		})
	}
}

// matchDescriptions proves the statement of every operation for the result node
// gives.
func matchDescriptions(test *testing.T, operations []describedOperation) {
	test.Helper()

	sources := make([]string, settings.EmptyLength, len(operations))
	for _, operation := range operations {
		sources = append(sources, operation.source)
	}

	results := evaluateInNode(test, sources)
	provesEach(test, len(operations), func(index int) (string, []smt.Declaration, smt.Term) {
		declared := smt.Declaration{Name: resultName + strconv.Itoa(index), Sort: smt.Float}
		actual := javaScriptNumber(test, results[index])

		return operations[index].source + givesResult + results[index], []smt.Declaration{declared},
			operations[index].statement(actual, smt.Variable(declared.Name, smt.Float))
	})
}

// provesEach proves a number of statements with one query. On a failure the
// counterexample names those that do not hold.
func provesEach(test *testing.T, count int, statement func(index int) (string, []smt.Declaration, smt.Term)) {
	test.Helper()

	declarations := make([]smt.Declaration, settings.EmptyLength, count)
	goals := make([]smt.Term, settings.EmptyLength, count)
	observed := make([]smt.Observed, settings.EmptyLength, count)

	for index := range count {
		label, declared, goal := statement(index)
		declarations = append(declarations, declared...)
		goals = append(goals, goal)
		observed = append(observed, smt.Observed{Label: label, Term: goal})
	}

	result := check(test, newSolver(test), &smt.Query{
		Declarations: declarations, Hypotheses: nil, Goal: smt.And(goals...), Observe: observed,
		Limit: settings.EmptyLength,
	})
	if result.Status == smt.Proved {
		return
	}

	test.Errorf("not every statement is proven: status %v %s", result.Status, result.Reason)

	for _, value := range result.Model {
		if value.Text != settings.TrueText {
			test.Errorf("%s: does not hold", value.Label)
		}
	}
}

func TestNumberOfBigIntegerMatchesNode(test *testing.T) {
	test.Parallel()

	sources := []string{
		"0n", "-1n", "9007199254740993n", "2n ** 1023n", "2n ** 1024n", "-(2n ** 1024n)", "2n ** 1024n - 2n ** 970n",
	}
	conversions := make([]string, settings.EmptyLength, len(sources))

	for _, source := range sources {
		conversions = append(conversions, inParentheses("Number", source))
	}

	results := evaluateInNode(test, conversions)
	provesEach(test, len(sources), func(index int) (string, []smt.Declaration, smt.Term) {
		return conversions[index], nil, smt.And(smt.FromBigInteger(javaScriptNumber(test, results[index])).Facts...)
	})
}

// textCall is a call of a text method with a JavaScript source, and the value
// the plugin gives it.
type textCall struct {
	source string
	value  smt.Term
}

// spacedTexts are texts with white space, with a character of two code units and
// with lone surrogates.
func spacedTexts() []javaScriptText {
	return slices.Concat(javaScriptTexts(), []javaScriptText{
		{source: `"\t a b\u00a0"`, typeScript: "\t a b\u00a0"},
		{source: `"\ufeff\u2003\n"`, typeScript: "\ufeff\u2003\n"},
		{source: `"\u200bx\u180e"`, typeScript: "\u200bx\u180e"},
		{source: `"a,b,,c"`, typeScript: "a,b,,c"},
	})
}

// splitCalls are the first parts of a text for some separators, each one found
// behind the separator that ends the one before it.
func splitCalls(text javaScriptText) []textCall {
	const (
		positions = 3
		missing   = "missing"
	)

	separators := []string{",", "b", " ", "a,b"}
	calls := make([]textCall, settings.EmptyLength, positions*len(separators))

	for _, separator := range separators {
		rest, exists := smt.StringLiteral(text.typeScript), smt.BooleanLiteral(true)
		separatorTerm := smt.StringLiteral(separator)

		for position := range positions {
			index := "[" + strconv.Itoa(position) + "] ?? " + strconv.Quote(missing)
			calls = append(calls, textCall{
				source: inParentheses("", inParentheses(text.source+".split", strconv.Quote(separator))+index),
				value:  smt.IfThenElse(exists, smt.Before(rest, separatorTerm), smt.StringLiteral(missing)),
			})
			exists = smt.And(exists, smt.Holds(rest, separatorTerm))
			rest = smt.Behind(rest, separatorTerm)
		}
	}

	return calls
}

// padCalls are the calls of padStart on a text.
func padCalls(test *testing.T, text javaScriptText) []textCall {
	test.Helper()

	term := smt.StringLiteral(text.typeScript)
	lengths := strings.Fields("-1 0 1 3 8")
	fillers := []string{"", "0", "xyz"}
	calls := make([]textCall, settings.EmptyLength, len(lengths)*len(fillers))

	for _, length := range lengths {
		for _, filler := range fillers {
			calls = append(calls, textCall{
				source: inParentheses(text.source+".padStart", length+betweenArguments+strconv.Quote(filler)),
				value:  smt.PaddedStart(term, int(parseJavaScriptNumber(test, length)), smt.StringLiteral(filler)),
			})
		}
	}

	return calls
}

// sliceBounds are arguments of slice.
func sliceBounds() []string {
	return strings.Fields("0 -0 1 -1 2 -2 0.9 -0.9 100 -100 1e300 -1e300 Infinity -Infinity NaN")
}

// sliceCalls are the calls of slice on a text, with a start and with a start
// and an end.
func sliceCalls(test *testing.T, text javaScriptText) []textCall {
	test.Helper()

	term := smt.StringLiteral(text.typeScript)
	bounds := sliceBounds()
	calls := make([]textCall, settings.EmptyLength, len(bounds)+len(bounds)*len(bounds))

	const slice = ".slice"

	for _, start := range bounds {
		first := parseJavaScriptNumber(test, start)
		calls = append(calls, textCall{
			source: inParentheses(text.source+slice, start), value: smt.Slice(term, first, nil),
		})

		for _, end := range bounds {
			last := parseJavaScriptNumber(test, end)
			calls = append(calls, textCall{
				source: inParentheses(text.source+slice, start+betweenArguments+end),
				value:  smt.Slice(term, first, &last),
			})
		}
	}

	return calls
}

// hexadecimalText is a JavaScript function that gives a text as TypeScript
// stores it, in hexadecimal digits: every code unit in UTF-8, also a surrogate.
const hexadecimalText = `((text) => Array.from({ length: text.length }, (_, index) => {
	const unit = text.charCodeAt(index);
	const last = 0x80 | (unit & 0x3f);
	if (unit < 0x80) return [unit];
	if (unit < 0x800) return [0xc0 | (unit >> 6), last];
	return [0xe0 | (unit >> 12), 0x80 | ((unit >> 6) & 0x3f), last];
}).flat().map((byte) => byte.toString(16).padStart(2, "0")).join(""))`

// textsInNode evaluates texts with node.
func textsInNode(test *testing.T, sources []string) []smt.Term {
	test.Helper()

	digits := make([]string, settings.EmptyLength, len(sources))
	for _, source := range sources {
		digits = append(digits, inParentheses(hexadecimalText, source))
	}

	texts := make([]smt.Term, settings.EmptyLength, len(sources))

	for _, result := range evaluateInNode(test, digits) {
		text, decodeError := hex.DecodeString(result)
		if decodeError != nil {
			test.Fatal(decodeError)
		}

		texts = append(texts, smt.StringLiteral(string(text)))
	}

	return texts
}

func TestTextMethodsMatchNode(test *testing.T) {
	test.Parallel()

	var calls []textCall

	for _, text := range spacedTexts() {
		calls = slices.Concat(calls, splitCalls(text), padCalls(test, text), sliceCalls(test, text))
	}

	sources := make([]string, settings.EmptyLength, len(calls))
	for _, call := range calls {
		sources = append(sources, call.source)
	}

	results := textsInNode(test, sources)
	provesEach(test, len(calls), func(index int) (string, []smt.Declaration, smt.Term) {
		call, result := calls[index], results[index]

		return call.source + givesResult + result.Text, nil, smt.Equal(call.value, result)
	})
}

// joinedLiteral is the literal of texts one after the other, each with | behind it.
func joinedLiteral(texts []smt.Term) string {
	var joined strings.Builder

	joined.WriteString(settings.QuotationMark)

	for _, text := range texts {
		withoutFirst := strings.TrimPrefix(text.Text, settings.QuotationMark)
		joined.WriteString(strings.TrimSuffix(withoutFirst, settings.QuotationMark))
		joined.WriteByte('|')
	}

	joined.WriteString(settings.QuotationMark)

	return joined.String()
}

// TestSplitLiteralMatchesNode compares the parts of texts that are known with
// those of node, also for the empty separator, which gives the code units.
func TestSplitLiteralMatchesNode(test *testing.T) {
	test.Parallel()

	const joined = `.map((part) => part + "|").join("")`

	separators := []string{"", ",", "b", " ", "a,b", `"`, `\`, "aa"}
	texts := slices.Concat(spacedTexts(), []javaScriptText{
		{source: `"aaa"`, typeScript: "aaa"},
		{source: `"\"a\\b\\\""`, typeScript: `"a\b\"`},
		{source: `"\\u{61}"`, typeScript: `\u{61}`},
	})
	sources := make([]string, settings.EmptyLength, len(texts)*len(separators))
	joinedParts := make([]string, settings.EmptyLength, len(texts)*len(separators))

	for _, text := range texts {
		for _, separator := range separators {
			split := inParentheses(text.source+".split", strconv.Quote(separator)) + joined
			parts := smt.SplitLiteral(smt.StringLiteral(text.typeScript), smt.StringLiteral(separator))

			sources = append(sources, inParentheses("", split))
			joinedParts = append(joinedParts, joinedLiteral(parts))
		}
	}

	for index, result := range textsInNode(test, sources) {
		if result.Text != joinedParts[index] {
			test.Errorf("%s: got %s, node %s", sources[index], joinedParts[index], result.Text)
		}
	}
}

// TestTrimMatchesNode shows that the facts of trim hold for the result of node
// and for no other text. The second part asks one question for each text, because
// z3 does not decide all of them together within the limit.
func TestTrimMatchesNode(test *testing.T) {
	test.Parallel()

	texts := spacedTexts()
	before := make([]string, settings.EmptyLength, len(texts))
	trimmed := make([]string, settings.EmptyLength, len(texts))
	after := make([]string, settings.EmptyLength, len(texts))

	for _, text := range texts {
		before = append(before, text.source+".slice(0, "+text.source+".length - "+text.source+".trimStart().length)")
		trimmed = append(trimmed, text.source+".trim()")
		after = append(after, inParentheses("", text.source+".trim() === \"\" ? \"\" : "+
			inParentheses(text.source+".slice", text.source+".trimEnd().length")))
	}

	spaceBefore, results, spaceAfter := textsInNode(test, before), textsInNode(test, trimmed), textsInNode(test, after)

	provesEach(test, len(texts), func(index int) (string, []smt.Declaration, smt.Term) {
		return trimmed[index], nil, smt.And(smt.Trimmed(smt.StringLiteral(texts[index].typeScript),
			spaceBefore[index], results[index], spaceAfter[index])...)
	})

	for index, text := range texts {
		test.Run(text.source, func(test *testing.T) {
			test.Parallel()

			const beforeName, afterName = "before", "after"

			spaceBefore, spaceAfter := smt.Variable(beforeName, smt.String), smt.Variable(afterName, smt.String)
			result := smt.Variable(resultName, smt.String)
			onlyResult := smt.Query{
				Declarations: []smt.Declaration{
					{Name: beforeName, Sort: smt.String},
					{Name: resultName, Sort: smt.String},
					{Name: afterName, Sort: smt.String},
				},
				Hypotheses: smt.Trimmed(smt.StringLiteral(text.typeScript), spaceBefore, result, spaceAfter),
				Goal:       smt.Equal(result, results[index]),
				Observe:    nil, Limit: settings.EmptyLength,
			}

			if checked := check(test, newSolver(test), &onlyResult); checked.Status != smt.Proved {
				test.Errorf("another result than %s is possible: %+v", results[index].Text, checked)
			}
		})
	}
}

// TestSliceLengthMatchesNode compares the length of a part of a text, computed
// from the length of the text and the two bounds, with node, and shows that the
// facts the prover states about it are true.
func TestSliceLengthMatchesNode(test *testing.T) {
	test.Parallel()

	const text = `"abc"`

	whole := smt.Length(smt.StringLiteral(strings.Trim(text, settings.QuotationMark)))
	bounds := sliceBounds()
	sources := make([]string, settings.EmptyLength, len(bounds)*len(bounds))

	for _, start := range bounds {
		for _, end := range bounds {
			sources = append(sources, inParentheses(text+".slice", start+betweenArguments+end)+".length")
		}
	}

	results := evaluateInNode(test, sources)
	provesEach(test, len(sources), func(index int) (string, []smt.Declaration, smt.Term) {
		start := javaScriptNumber(test, bounds[index/len(bounds)])
		end := javaScriptNumber(test, bounds[index%len(bounds)])
		from, until := smt.ClampedPosition(whole, start), smt.ClampedPosition(whole, end)
		length := smt.SliceLength(from, until)

		return sources[index] + givesResult + results[index], nil, smt.And(slices.Concat(
			[]smt.Term{smt.Equal(length, javaScriptNumber(test, results[index]))},
			smt.PositionFacts(whole, start, from), smt.PositionFacts(whole, end, until),
			smt.SliceFacts(from, until, length),
		)...)
	})
}

func TestLengthThresholdsHold(test *testing.T) {
	test.Parallel()

	texts := javaScriptTexts()
	thresholds := strings.Fields("-1 0 0.5 1 2 3 9007199254740991")

	provesEach(test, len(texts)*len(thresholds), func(index int) (string, []smt.Declaration, smt.Term) {
		text := smt.StringLiteral(texts[index/len(thresholds)].typeScript)
		threshold := parseJavaScriptNumber(test, thresholds[index%len(thresholds)])

		return texts[index/len(thresholds)].source, nil,
			smt.And(smt.LengthThreshold(text, smt.Length(text), threshold)...)
	})
}
