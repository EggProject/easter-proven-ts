package smt_test

import (
	"encoding/json"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenvironment"
	"github.com/ts-contracts/plugin/predicate"
	"github.com/ts-contracts/plugin/smt"
)

const (
	testRlimit = 10_000_000
	leftName   = "left"
	rightName  = "right"
)

func newSolver(test *testing.T) *smt.Solver {
	test.Helper()

	return &smt.Solver{Path: testenvironment.Z3(test), Rlimit: testRlimit}
}

func check(test *testing.T, solver *smt.Solver, query *smt.Query) smt.Result {
	test.Helper()

	result, checkError := solver.Check(query)
	if checkError != nil {
		test.Fatal(checkError)
	}

	return result
}

func parseJavaScriptNumber(test *testing.T, text string) float64 {
	test.Helper()

	switch text {
	case "NaN":
		return math.NaN()
	case "Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	case "-0":
		return math.Copysign(0, -1)
	}

	number, parseError := strconv.ParseFloat(text, 64)
	if parseError != nil {
		test.Fatalf("model value %q: %v", text, parseError)
	}

	return number
}

// TestAddSubIsNotIdentityInFloat64 verifies (a + b) - b === a is disproved
// under IEEE binary64 and that the counterexample really breaks it.
func TestAddSubIsNotIdentityInFloat64(test *testing.T) {
	test.Parallel()

	left, right := smt.Variable(leftName, smt.Float), smt.Variable(rightName, smt.Float)
	query := smt.Query{
		Declarations: []smt.Declaration{{Name: leftName, Sort: smt.Float}, {Name: rightName, Sort: smt.Float}},
		Hypotheses:   nil,
		Goal:         smt.Compare("===", smt.Arithmetic("-", smt.Arithmetic("+", left, right), right), left),
		Observe:      []smt.Observed{{Label: leftName, Term: left}, {Label: rightName, Term: right}},
	}

	result := check(test, newSolver(test), &query)
	if result.Status != smt.Disproved || len(result.Model) != 2 {
		test.Fatalf("expected a counterexample, got %+v", result)
	}

	leftNumber, rightNumber := parseJavaScriptNumber(
		test,
		result.Model[0].Text,
	), parseJavaScriptNumber(
		test,
		result.Model[1].Text,
	)
	if (leftNumber+rightNumber)-rightNumber == leftNumber {
		test.Fatalf("counterexample left=%v right=%v does not break the identity", leftNumber, rightNumber)
	}
	// The same goal over finite, non-negative inputs still fails: rounding.
	query.Hypotheses = []smt.Term{
		smt.IsFinite(left),
		smt.IsFinite(right),
		smt.Compare(">=", left, smt.Number(0)),
		smt.Compare(">=", right, smt.Number(0)),
	}

	result = check(test, newSolver(test), &query)

	leftNumber, rightNumber = parseJavaScriptNumber(
		test,
		result.Model[0].Text,
	), parseJavaScriptNumber(
		test,
		result.Model[1].Text,
	)
	if result.Status != smt.Disproved || (leftNumber+rightNumber)-rightNumber == leftNumber {
		test.Fatalf("expected a finite rounding counterexample, got %+v", result)
	}
}

// TestNumberEncodesExactBits verifies literals denote the exact double.
func TestNumberEncodesExactBits(test *testing.T) {
	test.Parallel()

	cases := map[float64]string{
		0.1:                  "(fp #b0 #b01111111011 #b1001100110011001100110011001100110011001100110011010)",
		math.Copysign(0, -1): "(fp #b1 #b00000000000 #b0000000000000000000000000000000000000000000000000000)",
		1:                    "(fp #b0 #b01111111111 #b0000000000000000000000000000000000000000000000000000)",
	}
	for number, want := range cases {
		encoded := smt.Number(number).Text
		if encoded != want {
			test.Errorf("Number(%v) = %s, want %s", number, encoded, want)
		}
	}

	if smt.Number(math.NaN()).Text != "(_ NaN 11 53)" || smt.Number(math.Inf(-1)).Text != "(_ -oo 11 53)" {
		test.Fatal("special values")
	}
}

// TestPointOnePlusPointTwo verifies 0.1 + 0.2 === 0.3 is false, as in JavaScript.
func TestPointOnePlusPointTwo(test *testing.T) {
	test.Parallel()

	sum := smt.Arithmetic("+", smt.Number(0.1), smt.Number(0.2))

	result := check(test, newSolver(test), &smt.Query{
		Declarations: nil,
		Hypotheses:   nil,
		Goal:         smt.Not(smt.Compare("===", sum, smt.Number(0.3))),
		Observe:      nil,
	})
	if result.Status != smt.Proved {
		test.Fatalf("0.1 + 0.2 !== 0.3 should be proved, got %+v", result)
	}
}

type mathCall struct {
	name      string
	arguments []float64
}

// javaScript renders the call as JavaScript source.
func (call mathCall) javaScript() string {
	rendered := make([]string, 0, len(call.arguments))
	for _, argument := range call.arguments {
		rendered = append(rendered, predicate.FormatNumber(argument))
	}

	return "Math." + call.name + "(" + strings.Join(rendered, ", ") + ")"
}

// mathCalls lists every supported Math builtin on edge values (signed zeros,
// halves, NaN, infinities).
func mathCalls() []mathCall {
	inputs := []float64{
		0, math.Copysign(0, -1), 0.5, -0.5, 1.5, -1.5, 2.5, -2.5, -0.2, 0.49999999999999994,
		4503599627370495.5, 1e300, -7.25, math.NaN(), math.Inf(1), math.Inf(-1),
	}
	pairs := [][2]float64{
		{0, math.Copysign(0, -1)},
		{math.Copysign(0, -1), 0},
		{1, math.NaN()},
		{-3, 2},
		{math.Inf(-1), 5},
	}
	unary := []string{"abs", "floor", "ceil", "trunc", "round"}
	binary := []string{"min", "max"}
	calls := make([]mathCall, 0, len(unary)*len(inputs)+len(binary)*len(pairs))

	for _, name := range unary {
		for _, input := range inputs {
			calls = append(calls, mathCall{name: name, arguments: []float64{input}})
		}
	}

	for _, name := range binary {
		for _, pair := range pairs {
			calls = append(calls, mathCall{name: name, arguments: pair[:]})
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
	expressions := make([]string, 0, len(calls))

	for _, call := range calls {
		expressions = append(expressions, call.javaScript())
	}

	want := evaluateInNode(test, expressions)
	solver := newSolver(test)

	for index, call := range calls {
		arguments := make([]smt.Term, 0, len(call.arguments))
		for _, argument := range call.arguments {
			arguments = append(arguments, smt.Number(argument))
		}

		encoded, found := smt.MathCall(call.name, arguments)
		if !found {
			test.Fatalf("Math.%s not encoded", call.name)
		}

		result := check(test, solver, &smt.Query{
			Declarations: []smt.Declaration{{Name: "result", Sort: smt.Float}},
			Hypotheses:   []smt.Term{smt.Equal(smt.Variable("result", smt.Float), encoded)},
			Goal:         smt.BooleanLiteral(false),
			Observe:      []smt.Observed{{Label: "result", Term: smt.Variable("result", smt.Float)}},
		})
		if result.Status != smt.Disproved || len(result.Model) != 1 {
			test.Fatalf("%s: %+v", expressions[index], result)
		}

		if result.Model[0].Text != want[index] {
			test.Errorf("%s: z3 %s, node %s", expressions[index], result.Model[0].Text, want[index])
		}
	}
}

// TestStringLengthOfConcatIsDecided is the regression test for a bug where
// s.length was compared in floating point: z3 exhausted its resource limit
// on `"Hello, " + name` being non-empty.
func TestStringLengthOfConcatIsDecided(test *testing.T) {
	test.Parallel()

	nonEmpty, parseError := predicate.Parse("s.length > 0", predicate.BaseString)
	if parseError != nil {
		test.Fatal(parseError)
	}

	const firstName, secondName = "first", "second"

	first := smt.Variable(firstName, smt.String)

	result := check(test, newSolver(test), &smt.Query{
		Declarations: []smt.Declaration{{Name: firstName, Sort: smt.String}},
		Hypotheses:   []smt.Term{smt.ApplyPredicate(nonEmpty, first)},
		Goal:         smt.ApplyPredicate(nonEmpty, smt.Concat(smt.StringLiteral("Hello, "), first)),
		Observe:      nil,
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
	})
	if result.Status != smt.Disproved {
		test.Fatalf("expected a counterexample, got %+v", result)
	}

	if result.Model[0].Text != result.Model[1].Text {
		test.Fatalf("counterexample should have equal strings: %+v", result.Model)
	}
}

// TestRlimitYieldsUnknown verifies a tiny resource limit gives unknown with
// a reason, never a wrong answer.
func TestRlimitYieldsUnknown(test *testing.T) {
	test.Parallel()

	solver := newSolver(test)
	solver.Rlimit = 1
	left, right := smt.Variable(leftName, smt.Float), smt.Variable(rightName, smt.Float)

	result := check(test, solver, &smt.Query{
		Declarations: []smt.Declaration{{Name: leftName, Sort: smt.Float}, {Name: rightName, Sort: smt.Float}},
		Hypotheses:   nil,
		Goal:         smt.Compare(">=", smt.Arithmetic("*", left, right), smt.Number(0)),
		Observe:      nil,
	})
	if result.Status != smt.Unknown || !strings.Contains(result.Reason, "rlimit") {
		test.Fatalf("expected unknown (rlimit), got %+v", result)
	}
}
