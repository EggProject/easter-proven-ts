package smt

import (
	"encoding/json"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenvironment"
	"github.com/ts-contracts/plugin/predicate"
)

func solver(test *testing.T) *Solver {
	return &Solver{Path: testenvironment.Z3(test), Rlimit: 10_000_000}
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

	number, parseJSError := strconv.ParseFloat(text, 64)
	if parseJSError != nil {
		test.Fatalf("model value %q: %v", text, parseJSError)
	}

	return number
}

// TestAddSubIsNotIdentityInFloat64 verifies (a + b) - b === a is disproved
// under IEEE binary64 and that the counterexample really breaks it.
func TestAddSubIsNotIdentityInFloat64(test *testing.T) {
	test.Parallel()

	left, right := Variable("a", Float), Variable("b", Float)
	query := Query{
		Declarations: []Declaration{{"a", Float}, {"b", Float}},
		Goal:         Compare("===", Arithmetic("-", Arithmetic("+", left, right), right), left),
		Observe:      []Observed{{Label: "a", Term: left}, {Label: "b", Term: right}},
	}

	result, testError := solver(test).Check(query)
	if testError != nil {
		test.Fatal(testError)
	}

	if result.Status != Disproved || len(result.Model) != 2 {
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
		test.Fatalf("counterexample a=%v b=%v does not break the identity", leftNumber, rightNumber)
	}
	// The same goal over finite, non-negative inputs still fails: rounding.
	query.Hypotheses = []Term{
		IsFinite(left),
		IsFinite(right),
		Compare(">=", left, Number(0)),
		Compare(">=", right, Number(0)),
	}

	result, testError = solver(test).Check(query)
	if testError != nil {
		test.Fatal(testError)
	}

	leftNumber, rightNumber = parseJavaScriptNumber(
		test,
		result.Model[0].Text,
	), parseJavaScriptNumber(
		test,
		result.Model[1].Text,
	)
	if result.Status != Disproved || (leftNumber+rightNumber)-rightNumber == leftNumber {
		test.Fatalf("expected a finite rounding counterexample, got %+v", result)
	}
}

// TestRealsWouldWronglyProveAddSub documents why numbers are not encoded as
// Reals: over the reals z3 proves the false JavaScript identity.
func TestRealsWouldWronglyProveAddSub(test *testing.T) {
	test.Parallel()

	z3 := testenvironment.Z3(test)
	script := "(declare-const a Real)(declare-const b Real)(assert (not (= (- (+ b a) b) a)))(check-sat)"
	command := exec.Command(z3, "-in", "-smt2")
	command.Stdin = strings.NewReader(script)

	out, _ := command.Output()
	if strings.TrimSpace(string(out)) != "unsat" {
		test.Fatalf("expected unsat over Reals, got %q", out)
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
		if got := Number(number).Text; got != want {
			test.Errorf("Number(%v) = %s, want %s", number, got, want)
		}
	}

	if Number(math.NaN()).Text != "(_ NaN 11 53)" || Number(math.Inf(-1)).Text != "(_ -oo 11 53)" {
		test.Fatal("special values")
	}
}

// TestPointOnePlusPointTwo verifies 0.1 + 0.2 === 0.3 is false, as in JS.
func TestPointOnePlusPointTwo(test *testing.T) {
	test.Parallel()

	result, testError := solver(
		test,
	).Check(Query{Goal: Not(Compare("===", Arithmetic("+", Number(0.1), Number(0.2)), Number(0.3)))})
	if testError != nil || result.Status != Proved {
		test.Fatalf("0.1 + 0.2 !== 0.3 should be proved, got %+v %v", result, testError)
	}
}

// TestMathBuiltinsMatchNode compares the SMT encoding of each supported Math
// builtin with node on edge values (signed zeros, halves, NaN, infinities).
func TestMathBuiltinsMatchNode(test *testing.T) {
	test.Parallel()

	node := testenvironment.Node(test)
	solver := solver(test)
	inputs := []float64{
		0,
		math.Copysign(0, -1),
		0.5,
		-0.5,
		1.5,
		-1.5,
		2.5,
		-2.5,
		-0.2,
		0.49999999999999994,
		4503599627370495.5,
		1e300,
		-7.25,
		math.NaN(),
		math.Inf(1),
		math.Inf(-1),
	}
	pairs := [][2]float64{
		{0, math.Copysign(0, -1)},
		{math.Copysign(0, -1), 0},
		{1, math.NaN()},
		{-3, 2},
		{math.Inf(-1), 5},
	}
	render := func(number float64) string { return predicate.FormatNumber(number) }

	var expressions []string

	type job struct {
		name      string
		arguments []float64
	}

	var jobs []job

	for _, functionNode := range []string{"abs", "floor", "ceil", "trunc", "round"} {
		for _, value := range inputs {
			jobs = append(jobs, job{functionNode, []float64{value}})
			expressions = append(expressions, "Math."+functionNode+"("+render(value)+")")
		}
	}

	for _, functionNode := range []string{"min", "max"} {
		for _, pair := range pairs {
			jobs = append(jobs, job{functionNode, pair[:]})
			expressions = append(expressions, "Math."+functionNode+"("+render(pair[0])+", "+render(pair[1])+")")
		}
	}

	script := "const r = [" + strings.Join(
		expressions,
		",",
	) + "].map((v) => Object.is(v, -0) ? \"-0\" : String(v)); console.log(JSON.stringify(r));"

	out, testError := exec.Command(node, "-e", script).Output()
	if testError != nil {
		test.Fatal(testError)
	}

	var want []string
	if testError := json.Unmarshal(out, &want); testError != nil {
		test.Fatal(testError)
	}

	for index, innerIndex := range jobs {
		arguments := make([]Term, len(innerIndex.arguments))
		for key, left := range innerIndex.arguments {
			arguments[key] = Number(left)
		}

		term, found := MathCall(innerIndex.name, arguments)
		if !found {
			test.Fatalf("Math.%s not encoded", innerIndex.name)
		}

		value := Variable("x", Float)

		result, testError := solver.Check(
			Query{
				Declarations: []Declaration{{"x", Float}},
				Hypotheses:   []Term{{Text: "(= x " + term.Text + ")", Sort: Boolean}},
				Goal:         BooleanLiteral(false),
				Observe:      []Observed{{Label: "x", Term: value}},
			},
		)
		if testError != nil || result.Status != Disproved || len(result.Model) != 1 {
			test.Fatalf("%s: %+v %v", expressions[index], result, testError)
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

	predicate, _ := predicate.Parse("s.length > 0", predicate.BaseString)
	name := Variable("name", String)

	result, testError := solver(test).Check(Query{
		Declarations: []Declaration{{"name", String}},
		Hypotheses:   []Term{ApplyPredicate(predicate, name)},
		Goal:         ApplyPredicate(predicate, Concat(StringLiteral("Hello, "), name)),
	})
	if testError != nil || result.Status != Proved {
		test.Fatalf("expected proved, got %+v %v", result, testError)
	}

	secondTerm := Variable("t", String)

	result, testError = solver(test).Check(Query{
		Declarations: []Declaration{{"name", String}, {"t", String}},
		Hypotheses:   []Term{ApplyPredicate(predicate, name), ApplyPredicate(predicate, secondTerm)},
		Goal:         ApplyPredicate(predicate, IfThenElse(Equal(name, secondTerm), StringLiteral(""), name)),
		Observe:      []Observed{{Label: "name", Term: name}, {Label: "t", Term: secondTerm}},
	})
	if testError != nil || result.Status != Disproved {
		test.Fatalf("expected a counterexample, got %+v %v", result, testError)
	}

	if result.Model[0].Text != result.Model[1].Text {
		test.Fatalf("counterexample should have equal strings: %+v", result.Model)
	}
}

// TestRlimitYieldsUnknown verifies a tiny resource limit gives unknown with
// a reason, never a wrong answer.
func TestRlimitYieldsUnknown(test *testing.T) {
	test.Parallel()

	solver := solver(test)
	solver.Rlimit = 1
	left, right := Variable("a", Float), Variable("b", Float)

	result, testError := solver.Check(
		Query{
			Declarations: []Declaration{{"a", Float}, {"b", Float}},
			Goal:         Compare(">=", Arithmetic("*", left, right), Number(0)),
		},
	)
	if testError != nil || result.Status != Unknown || !strings.Contains(result.Reason, "rlimit") {
		test.Fatalf("expected unknown (rlimit), got %+v %v", result, testError)
	}
}

// TestRenderValueParsesModels verifies model values become JS text.
func TestRenderValueParsesModels(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"(_ -zero 11 53)":                        "-0",
		"(_ +oo 11 53)":                          "Infinity",
		"(_ NaN 11 53)":                          "NaN",
		"(fp #b0 #b01111111111 #x8000000000000)": "1.5",
		`"a""b\u{1f600}"`:                        strconv.Quote("a\"b\U0001F600"),
	}
	for input, want := range cases {
		expressions, testError := parseSymbolicExpressions(input)
		if testError != nil {
			test.Fatal(testError)
		}

		if got := RenderValue(expressions[0]); got != want {
			test.Errorf("%s: got %s, want %s", input, got, want)
		}
	}
}
