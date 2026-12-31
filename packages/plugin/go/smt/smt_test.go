package smt_test

import (
	"encoding/json"
	"errors"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

const (
	leftName   = "left"
	rightName  = "right"
	resultName = "result"
	// zeroSource is the number 0 as JavaScript prints it.
	zeroSource = "0"
	// expectedCounterexample is the failure of a test that expects a disproof.
	expectedCounterexample = "expected a counterexample, got %+v"
	// firstValue and secondValue index the values of a counterexample.
	firstValue  = 0
	secondValue = 1
)

func newSolver(test *testing.T) *smt.Solver {
	test.Helper()

	return &smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.TestResourceLimit}
}

func check(test *testing.T, solver *smt.Solver, query *smt.Query) smt.Result {
	test.Helper()

	result, checkError := solver.Check(query)
	if checkError != nil {
		test.Fatal(checkError)
	}

	return result
}

// parseJavaScriptNumber reads a number the way JavaScript prints it.
func parseJavaScriptNumber(test *testing.T, text string) float64 {
	test.Helper()

	if number, found := specialNumbers()[text]; found {
		return number
	}

	number, parseError := strconv.ParseFloat(text, settings.DoubleBits)
	if parseError != nil {
		test.Fatalf("model value %q: %v", text, parseError)
	}

	return number
}

// specialNumbers are the numbers JavaScript prints by name, and -0.
func specialNumbers() map[string]float64 {
	return map[string]float64{
		"NaN":       math.NaN(),
		"Infinity":  math.Inf(settings.PositiveSign),
		"-Infinity": math.Inf(settings.NegativeSign),
		"-0":        math.Copysign(settings.Zero, settings.NegativeSign),
	}
}

// javaScriptNumber encodes a number written as JavaScript prints it.
func javaScriptNumber(test *testing.T, text string) smt.Term {
	test.Helper()

	return smt.Number(parseJavaScriptNumber(test, text))
}

// javaScriptNumbers encodes numbers written as JavaScript prints them.
func javaScriptNumbers(test *testing.T, texts ...string) []smt.Term {
	test.Helper()

	terms := make([]smt.Term, settings.EmptyLength, len(texts))
	for _, text := range texts {
		terms = append(terms, javaScriptNumber(test, text))
	}

	return terms
}

// TestAddSubIsNotIdentityInFloat64 verifies (a + b) - b === a is disproved
// under IEEE binary64 and that the counterexample really breaks it.
func TestAddSubIsNotIdentityInFloat64(test *testing.T) {
	test.Parallel()

	left, right := smt.Variable(leftName, smt.Float), smt.Variable(rightName, smt.Float)
	query := smt.Query{
		Declarations: []smt.Declaration{{Name: leftName, Sort: smt.Float}, {Name: rightName, Sort: smt.Float}},
		Hypotheses:   nil,
		Goal: smt.Compare(
			"===",
			smt.Arithmetic(settings.Subtraction, smt.Arithmetic("+", left, right), right),
			left,
		),
		Observe: []smt.Observed{{Label: leftName, Term: left}, {Label: rightName, Term: right}},
		Limit:   settings.EmptyLength,
	}

	result := check(test, newSolver(test), &query)
	if result.Status != smt.Disproved || len(result.Model) != len(query.Observe) {
		test.Fatalf(expectedCounterexample, result)
	}

	if keepsIdentity(test, result) {
		test.Fatalf("counterexample %+v does not break the identity", result.Model)
	}
	// The same goal over finite, non-negative inputs still fails: rounding.
	zeroTerm := javaScriptNumber(test, zeroSource)
	query.Hypotheses = []smt.Term{
		smt.IsFinite(left),
		smt.IsFinite(right),
		smt.Compare(settings.GreaterOrEqual, left, zeroTerm),
		smt.Compare(settings.GreaterOrEqual, right, zeroTerm),
	}

	result = check(test, newSolver(test), &query)
	if result.Status != smt.Disproved || keepsIdentity(test, result) {
		test.Fatalf("expected a finite rounding counterexample, got %+v", result)
	}
}

// keepsIdentity reports whether the counterexample left, right of a query
// keeps (left + right) - right === left, that is, does not break it.
func keepsIdentity(test *testing.T, result smt.Result) bool {
	test.Helper()

	left := parseJavaScriptNumber(test, result.Model[firstValue].Text)
	right := parseJavaScriptNumber(test, result.Model[secondValue].Text)

	return (left+right)-right == left
}

// TestNumberEncodesExactBits verifies literals denote the exact double.
func TestNumberEncodesExactBits(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"0.1":       "(fp #b0 #b01111111011 #b1001100110011001100110011001100110011001100110011010)",
		"-0":        "(fp #b1 #b00000000000 #b0000000000000000000000000000000000000000000000000000)",
		"1":         "(fp #b0 #b01111111111 #b0000000000000000000000000000000000000000000000000000)",
		"NaN":       "(_ NaN 11 53)",
		"-Infinity": "(_ -oo 11 53)",
	}
	for number, want := range cases {
		encoded := javaScriptNumber(test, number).Text
		if encoded != want {
			test.Errorf("Number(%s) = %s, want %s", number, encoded, want)
		}
	}
}

// TestPointOnePlusPointTwo verifies 0.1 + 0.2 === 0.3 is false, as in JavaScript.
func TestPointOnePlusPointTwo(test *testing.T) {
	test.Parallel()

	sum := smt.Arithmetic("+", javaScriptNumber(test, "0.1"), javaScriptNumber(test, "0.2"))

	result := check(test, newSolver(test), &smt.Query{
		Declarations: nil,
		Hypotheses:   nil,
		Goal:         smt.Not(smt.Compare("===", sum, javaScriptNumber(test, "0.3"))),
		Observe:      nil, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Proved {
		test.Fatalf("0.1 + 0.2 !== 0.3 should be proved, got %+v", result)
	}
}

// mathCall is a call of a Math builtin, with its arguments written as
// JavaScript prints them.
type mathCall struct {
	name      string
	arguments []string
}

// javaScript renders the call as JavaScript source.
func (call mathCall) javaScript() string {
	return "Math." + call.name + "(" + strings.Join(call.arguments, ", ") + ")"
}

// mathCalls lists every supported Math builtin on edge values (signed zeros,
// halves, NaN, infinities).
func mathCalls() []mathCall {
	inputs := strings.Fields("0 -0 0.5 -0.5 1.5 -1.5 2.5 -2.5 -0.2 0.49999999999999994 " +
		"4503599627370495.5 1e300 -7.25 NaN Infinity -Infinity")
	pairs := []string{"0 -0", "-0 0", "1 NaN", "-3 2", "-Infinity 5"}
	unary := []string{"abs", "floor", "ceil", "trunc", "round"}
	binary := []string{"min", "max"}
	calls := make([]mathCall, settings.EmptyLength, len(unary)*len(inputs)+len(binary)*len(pairs))

	for _, name := range unary {
		for _, input := range inputs {
			calls = append(calls, mathCall{name: name, arguments: []string{input}})
		}
	}

	for _, name := range binary {
		for _, pair := range pairs {
			calls = append(calls, mathCall{name: name, arguments: strings.Fields(pair)})
		}
	}

	return calls
}

// evaluateInNode returns what node prints for each expression, with -0 kept
// visible.
func evaluateInNode(test *testing.T, expressions []string) []string {
	test.Helper()
	testenvironment.Node(test)

	script := "const results = [" + strings.Join(expressions, ",") +
		"].map((value) => Object.is(value, -0) ? \"-0\" : String(value)); console.log(JSON.stringify(results));"
	command := exec.CommandContext(test.Context(), "node", "-")
	command.Stdin = strings.NewReader(script)

	output, nodeError := command.Output()
	if nodeError != nil {
		test.Fatal(nodeError)
	}

	var results []string

	decodeError := json.Unmarshal(output, &results)
	if decodeError != nil {
		test.Fatal(decodeError)
	}

	return results
}

// TestMathBuiltinsMatchNode compares the SMT encoding of each supported Math
// builtin with node on edge values.
func TestMathBuiltinsMatchNode(test *testing.T) {
	test.Parallel()

	calls := mathCalls()
	expressions := make([]string, settings.EmptyLength, len(calls))

	for _, call := range calls {
		expressions = append(expressions, call.javaScript())
	}

	want := evaluateInNode(test, expressions)
	solver := newSolver(test)

	for index, call := range calls {
		if result := solveMathCall(test, solver, call); result != want[index] {
			test.Errorf("%s: z3 %s, node %s", expressions[index], result, want[index])
		}
	}
}

// solveMathCall returns the value z3 gives the encoding of a Math call.
func solveMathCall(test *testing.T, solver *smt.Solver, call mathCall) string {
	test.Helper()

	encoded, found := smt.MathCall(call.name, javaScriptNumbers(test, call.arguments...))
	if !found {
		test.Fatalf("Math.%s not encoded", call.name)
	}

	query := smt.Query{
		Declarations: []smt.Declaration{{Name: resultName, Sort: smt.Float}},
		Hypotheses:   []smt.Term{smt.Equal(smt.Variable(resultName, smt.Float), encoded)},
		Goal:         smt.BooleanLiteral(false),
		Observe:      []smt.Observed{{Label: resultName, Term: smt.Variable(resultName, smt.Float)}},
		Limit:        settings.EmptyLength,
	}

	result := check(test, solver, &query)
	if result.Status != smt.Disproved || len(result.Model) != len(query.Observe) {
		test.Fatalf("%s: %+v", call.javaScript(), result)
	}

	return result.Model[firstValue].Text
}

// javaScriptText is a text as JavaScript source and as TypeScript gives it to
// the plugin: a lone surrogate in three bytes that are not valid UTF-8.
type javaScriptText struct {
	source     string
	typeScript string
}

// javaScriptTexts lists texts whose UTF-16 code units differ from their
// characters (surrogate pairs, joined and split halves), lone surrogates, the
// last character of one unit, and the characters around U+2FFFF, the last one of
// z3 without settings.StringEncodingOption.
func javaScriptTexts() []javaScriptText {
	return []javaScriptText{
		{source: `""`, typeScript: ""},
		{source: `"\u00e9"`, typeScript: "\u00e9"},
		{source: `"\ud83d"`, typeScript: "\xed\xa0\xbd"},
		{source: `"\ude00"`, typeScript: "\xed\xb8\x80"},
		{source: "\"\\ud83d\\\n\\ude00\"", typeScript: "\xed\xa0\xbd\xed\xb8\x80"},
		{source: `"\u{1f600}"`, typeScript: "\U0001F600"},
		{source: `"\ufffd"`, typeScript: "\ufffd"},
		{source: `"\uffff"`, typeScript: "\uffff"},
		{source: `"\u{10000}"`, typeScript: "\U00010000"},
		{source: `"\u{2ffff}"`, typeScript: "\U0002FFFF"},
		{source: `"\u{30000}"`, typeScript: "\U00030000"},
		{source: `"\\u{30000}"`, typeScript: `\u{30000}`},
		{source: `"\u{10ffff}"`, typeScript: "\U0010FFFF"},
	}
}

// stringExpressions lists JavaScript expressions with their encodings: the
// length of a text, the length of two joined texts, and whether a text and two
// joined halves of a pair equal a text.
func stringExpressions() []smt.Observed {
	const perText, perPair = 2, 2

	texts := javaScriptTexts()
	expressions := make([]smt.Observed, settings.EmptyLength, len(texts)*(perText+perPair*len(texts)))
	joined := smt.Concatenate(smt.StringLiteral("\xed\xa0\xbd"), smt.StringLiteral("\xed\xb8\x80"))

	for _, left := range texts {
		leftTerm := smt.StringLiteral(left.typeScript)
		expressions = append(expressions,
			smt.Observed{Label: left.source + ".length", Term: smt.Length(leftTerm)},
			smt.Observed{Label: `"\ud83d" + "\ude00" === ` + left.source, Term: smt.Equal(joined, leftTerm)},
		)

		for _, right := range texts {
			rightTerm := smt.StringLiteral(right.typeScript)
			expressions = append(expressions,
				smt.Observed{Label: left.source + " === " + right.source, Term: smt.Equal(leftTerm, rightTerm)},
				smt.Observed{
					Label: "(" + left.source + " + " + right.source + ").length",
					Term:  smt.Length(smt.Concatenate(leftTerm, rightTerm)),
				},
			)
		}
	}

	return expressions
}

// TestStringsMatchNode compares the SMT encoding of strings with node. One
// query asks z3 for the value of every expression.
func TestStringsMatchNode(test *testing.T) {
	test.Parallel()

	expressions := stringExpressions()
	sources := make([]string, settings.EmptyLength, len(expressions))

	for _, expression := range expressions {
		sources = append(sources, expression.Label)
	}

	want := evaluateInNode(test, sources)

	result := check(test, newSolver(test), &smt.Query{
		Declarations: nil,
		Hypotheses:   nil,
		Goal:         smt.BooleanLiteral(false),
		Observe:      expressions, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Disproved || len(result.Model) != len(expressions) {
		test.Fatalf(expectedCounterexample, result)
	}

	for index, value := range result.Model {
		if value.Text != want[index] {
			test.Errorf("%s: z3 %s, node %s", value.Label, value.Text, want[index])
		}
	}
}

// TestCharactersOfTheSolverAreCodeUnits verifies that a string constant holds
// only UTF-16 code units: no text of the length 1 has a character above U+FFFF,
// which JavaScript counts as two, and U+FFFF itself is one. z3 ignores an option
// with a wrong value without an error, so the answer is checked.
func TestCharactersOfTheSolverAreCodeUnits(test *testing.T) {
	test.Parallel()

	const (
		textName   = "text"
		singleUnit = 1
		// lastUnit is the last code unit, and unitBefore the one before it.
		lastUnit   = 0xffff
		unitBefore = 0xfffe
	)

	text := smt.Variable(textName, smt.String)
	solver := newSolver(test)

	for bound, want := range map[int]smt.Status{unitBefore: smt.Disproved, lastUnit: smt.Proved} {
		result := check(test, solver, &smt.Query{
			Declarations: []smt.Declaration{{Name: textName, Sort: smt.String}},
			Hypotheses: []smt.Term{
				smt.Equal(smt.Length(text), smt.Number(singleUnit)),
				{Text: "(> (str.to_code text) " + strconv.Itoa(bound) + ")", Sort: smt.Boolean},
			},
			Goal:    smt.BooleanLiteral(false),
			Observe: nil, Limit: settings.EmptyLength,
		})
		if result.Status != want {
			test.Errorf("a character above U+%X: got %+v, want %v", bound, result, want)
		}
	}
}

// TestStringLengthOfConcatenationIsDecided is the regression test for a bug where
// value.length was compared in floating point: z3 exhausted its resource limit
// on `"Hello, " + name` being non-empty.
func TestStringLengthOfConcatenationIsDecided(test *testing.T) {
	test.Parallel()

	nonEmpty, parseError := predicate.Parse("value.length > 0", predicate.BaseString)
	if parseError != nil {
		test.Fatal(parseError)
	}

	const firstName, secondName = "first", "second"

	first := smt.Variable(firstName, smt.String)

	result := check(test, newSolver(test), &smt.Query{
		Declarations: []smt.Declaration{{Name: firstName, Sort: smt.String}},
		Hypotheses:   []smt.Term{smt.ApplyPredicate(nonEmpty, first)},
		Goal:         smt.ApplyPredicate(nonEmpty, smt.Concatenate(smt.StringLiteral("Hello, "), first)),
		Observe:      nil, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Proved {
		test.Fatalf("expected proved, got %+v", result)
	}

	second := smt.Variable(secondName, smt.String)

	result = check(test, newSolver(test), &smt.Query{
		Declarations: []smt.Declaration{{Name: firstName, Sort: smt.String}, {Name: secondName, Sort: smt.String}},
		Hypotheses:   []smt.Term{smt.ApplyPredicate(nonEmpty, first), smt.ApplyPredicate(nonEmpty, second)},
		Goal: smt.ApplyPredicate(
			nonEmpty,
			smt.IfThenElse(smt.Equal(first, second), smt.StringLiteral(""), first),
		),
		Observe: []smt.Observed{{Label: firstName, Term: first}, {Label: secondName, Term: second}},
		Limit:   settings.EmptyLength,
	})
	if result.Status != smt.Disproved {
		test.Fatalf(expectedCounterexample, result)
	}

	if result.Model[firstValue].Text != result.Model[secondValue].Text {
		test.Fatalf("counterexample should have equal strings: %+v", result.Model)
	}
}

// TestStringAndFloatingPointQueryIsDecided verifies that a query with a
// string constant beside floating-point arithmetic is decided. z3 5.5.0 made
// theory_nseq its only string solver (its RELEASE_NOTES.md, "Version 5.5.0"),
// and its default tactic answered unknown, "incomplete (theory nseq)", for
// text.length > 0 beside number - 1 > 0, which z3 4.13.4 disproved
// (tests/fixtures/objects-wrong, tests/fixtures/array-operations-wrong).
func TestStringAndFloatingPointQueryIsDecided(test *testing.T) {
	test.Parallel()

	const textName, floatName = "text", "number"

	text, number := smt.Variable(textName, smt.String), smt.Variable(floatName, smt.Float)
	zeroTerm := javaScriptNumber(test, zeroSource)

	result := check(test, newSolver(test), &smt.Query{
		Declarations: []smt.Declaration{{Name: textName, Sort: smt.String}, {Name: floatName, Sort: smt.Float}},
		Hypotheses:   []smt.Term{smt.Compare(settings.GreaterThan, smt.Length(text), zeroTerm)},
		Goal: smt.Compare(
			settings.GreaterThan,
			smt.Arithmetic(settings.Subtraction, number, javaScriptNumber(test, "1")),
			zeroTerm,
		),
		Observe: nil, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Disproved {
		test.Fatalf(expectedCounterexample, result)
	}
}

// TestOnlyAMentionedStringSelectsTheStringTactic verifies that a query keeps the
// default tactic when it declares a string that no formula mentions: the string
// tactic took eight times the steps for the same floating-point terms.
func TestOnlyAMentionedStringSelectsTheStringTactic(test *testing.T) {
	test.Parallel()

	const textName, floatName = "text", "number"

	zeroTerm := javaScriptNumber(test, zeroSource)
	positive := smt.Compare(settings.GreaterThan, smt.Variable(floatName, smt.Float), zeroTerm)
	filled := smt.Compare(settings.GreaterThan, smt.Length(smt.Variable(textName, smt.String)), zeroTerm)

	for _, current := range []struct {
		hypotheses []smt.Term
		observe    []smt.Observed
		goal       smt.Term
		selects    bool
	}{
		{hypotheses: nil, observe: nil, goal: positive, selects: false},
		{hypotheses: []smt.Term{filled}, observe: nil, goal: positive, selects: true},
		{hypotheses: nil, observe: nil, goal: filled, selects: true},
		{hypotheses: nil, observe: []smt.Observed{{Label: textName, Term: filled}}, goal: positive, selects: true},
	} {
		script := newSolver(test).Script(&smt.Query{
			Declarations: []smt.Declaration{{Name: textName, Sort: smt.String}, {Name: floatName, Sort: smt.Float}},
			Hypotheses:   current.hypotheses, Goal: current.goal, Observe: current.observe, Limit: settings.EmptyLength,
		})
		if strings.Contains(script, settings.StringTactic) != current.selects {
			test.Errorf("expected the string tactic: %t, got the script:\n%s", current.selects, script)
		}
	}
}

// TestRlimitYieldsUnknown verifies a tiny resource limit gives unknown with
// a reason, never a wrong answer.
func TestRlimitYieldsUnknown(test *testing.T) {
	test.Parallel()

	solver := newSolver(test)
	solver.Rlimit = settings.ExhaustedResourceLimit
	left, right := smt.Variable(leftName, smt.Float), smt.Variable(rightName, smt.Float)

	result := check(test, solver, &smt.Query{
		Declarations: []smt.Declaration{{Name: leftName, Sort: smt.Float}, {Name: rightName, Sort: smt.Float}},
		Hypotheses:   nil,
		Goal: smt.Compare(
			settings.GreaterOrEqual,
			smt.Arithmetic("*", left, right),
			javaScriptNumber(test, zeroSource),
		),
		Observe: nil, Limit: settings.EmptyLength,
	})
	if result.Status != smt.Unknown || !strings.Contains(result.Reason, "rlimit") {
		test.Fatalf("expected unknown (rlimit), got %+v", result)
	}
}

// TestSolverThatCannotStartIsUnavailable verifies that a solver without a path, as
// the plugin has it while no verified copy of z3 exists, proves nothing, and that a
// file that is there but cannot be started has the same error.
func TestSolverThatCannotStartIsUnavailable(test *testing.T) {
	test.Parallel()
	expectUnavailable(test, "")
	expectUnavailable(test, test.TempDir())
}

func expectUnavailable(test *testing.T, path string) {
	test.Helper()

	solver := smt.Solver{Path: path, Rlimit: settings.TestResourceLimit}
	result, checkError := solver.Check(&smt.Query{
		Declarations: nil,
		Hypotheses:   nil,
		Goal:         smt.BooleanLiteral(false),
		Observe:      nil, Limit: settings.EmptyLength,
	})

	if _, isUnavailable := errors.AsType[*smt.UnavailableError](checkError); !isUnavailable {
		test.Errorf("expected an UnavailableError for the path %q, got %v", path, checkError)
	}

	if result.Status != smt.Unknown {
		test.Errorf("expected unknown for the path %q, got %+v", path, result)
	}
}

// TestScriptPinsTheRandomSeeds verifies that every script states the seeds of
// the SMT core and of the SAT solver, so a changed default of z3 cannot change
// an answer. Every test that runs z3 shows that z3 accepts both options.
func TestScriptPinsTheRandomSeeds(test *testing.T) {
	test.Parallel()

	solver := smt.Solver{Path: "", Rlimit: settings.TestResourceLimit}
	script := solver.Script(&smt.Query{
		Declarations: nil,
		Hypotheses:   nil,
		Goal:         smt.BooleanLiteral(true),
		Observe:      nil, Limit: settings.EmptyLength,
	})

	for _, option := range []string{"(set-option :smt.random_seed 0)", "(set-option :sat.random_seed 0)"} {
		if !strings.Contains(script, option+"\n") {
			test.Errorf("the script does not contain %s:\n%s", option, script)
		}
	}
}

// TestNumberLiteralIsKnownOnlyForLiterals verifies that the number a literal
// term denotes is known (an array index written as a constant), and that a
// constant or a computed term has none.
func TestNumberLiteralIsKnownOnlyForLiterals(test *testing.T) {
	test.Parallel()

	const index = 3

	literal := smt.Number(index)
	if number, found := literal.NumberLiteral(); !found || number != index {
		test.Errorf("Number(%d).NumberLiteral() = %v, %v", index, number, found)
	}

	for _, term := range []smt.Term{
		smt.Variable(leftName, smt.Float),
		smt.Negate(smt.Number(index)),
	} {
		if _, found := term.NumberLiteral(); found {
			test.Errorf("%s has a number literal", term.Text)
		}
	}
}
