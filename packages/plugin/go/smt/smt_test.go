package smt

import (
	"encoding/json"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenv"
	"github.com/ts-contracts/plugin/predicate"
)

func solver(t *testing.T) *Solver {
	return &Solver{Path: testenv.Z3(t), Rlimit: 10_000_000}
}

func parseJS(t *testing.T, text string) float64 {
	t.Helper()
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
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		t.Fatalf("model value %q: %v", text, err)
	}
	return v
}

// TestAddSubIsNotIdentityInFloat64 verifies (a + b) - b === a is disproved
// under IEEE binary64 and that the counterexample really breaks it.
func TestAddSubIsNotIdentityInFloat64(t *testing.T) {
	a, b := Var("a", Float), Var("b", Float)
	q := Query{
		Decls:   []Decl{{"a", Float}, {"b", Float}},
		Goal:    Compare("===", Arith("-", Arith("+", a, b), b), a),
		Observe: []Observed{{"a", a}, {"b", b}},
	}
	res, err := solver(t).Check(q)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != Disproved || len(res.Model) != 2 {
		t.Fatalf("expected a counterexample, got %+v", res)
	}
	av, bv := parseJS(t, res.Model[0].Text), parseJS(t, res.Model[1].Text)
	if (av+bv)-bv == av {
		t.Fatalf("counterexample a=%v b=%v does not break the identity", av, bv)
	}
	// The same goal over finite, non-negative inputs still fails: rounding.
	q.Hyps = []Term{IsFinite(a), IsFinite(b), Compare(">=", a, Num(0)), Compare(">=", b, Num(0))}
	res, err = solver(t).Check(q)
	if err != nil {
		t.Fatal(err)
	}
	av, bv = parseJS(t, res.Model[0].Text), parseJS(t, res.Model[1].Text)
	if res.Status != Disproved || (av+bv)-bv == av {
		t.Fatalf("expected a finite rounding counterexample, got %+v", res)
	}
}

// TestRealsWouldWronglyProveAddSub documents why numbers are not encoded as
// Reals: over the reals z3 proves the false JavaScript identity.
func TestRealsWouldWronglyProveAddSub(t *testing.T) {
	z3 := testenv.Z3(t)
	script := "(declare-const a Real)(declare-const b Real)(assert (not (= (- (+ a b) b) a)))(check-sat)"
	cmd := exec.Command(z3, "-in", "-smt2")
	cmd.Stdin = strings.NewReader(script)
	out, _ := cmd.Output()
	if strings.TrimSpace(string(out)) != "unsat" {
		t.Fatalf("expected unsat over Reals, got %q", out)
	}
}

// TestNumEncodesExactBits verifies literals denote the exact double.
func TestNumEncodesExactBits(t *testing.T) {
	cases := map[float64]string{
		0.1:                   "(fp #b0 #b01111111011 #b1001100110011001100110011001100110011001100110011010)",
		math.Copysign(0, -1):  "(fp #b1 #b00000000000 #b0000000000000000000000000000000000000000000000000000)",
		1:                     "(fp #b0 #b01111111111 #b0000000000000000000000000000000000000000000000000000)",
	}
	for v, want := range cases {
		if got := Num(v).S; got != want {
			t.Errorf("Num(%v) = %s, want %s", v, got, want)
		}
	}
	if Num(math.NaN()).S != "(_ NaN 11 53)" || Num(math.Inf(-1)).S != "(_ -oo 11 53)" {
		t.Fatal("special values")
	}
}

// TestPointOnePlusPointTwo verifies 0.1 + 0.2 === 0.3 is false, as in JS.
func TestPointOnePlusPointTwo(t *testing.T) {
	res, err := solver(t).Check(Query{Goal: Not(Compare("===", Arith("+", Num(0.1), Num(0.2)), Num(0.3)))})
	if err != nil || res.Status != Proved {
		t.Fatalf("0.1 + 0.2 !== 0.3 should be proved, got %+v %v", res, err)
	}
}

// TestMathBuiltinsMatchNode compares the SMT encoding of each supported Math
// builtin with node on edge values (signed zeros, halves, NaN, infinities).
func TestMathBuiltinsMatchNode(t *testing.T) {
	node := testenv.Node(t)
	s := solver(t)
	inputs := []float64{0, math.Copysign(0, -1), 0.5, -0.5, 1.5, -1.5, 2.5, -2.5, -0.2, 0.49999999999999994, 4503599627370495.5, 1e300, -7.25, math.NaN(), math.Inf(1), math.Inf(-1)}
	pairs := [][2]float64{{0, math.Copysign(0, -1)}, {math.Copysign(0, -1), 0}, {1, math.NaN()}, {-3, 2}, {math.Inf(-1), 5}}
	render := func(v float64) string { return predicate.FormatNumber(v) }
	var exprs []string
	type job struct {
		name string
		args []float64
	}
	var jobs []job
	for _, fn := range []string{"abs", "floor", "ceil", "trunc", "round"} {
		for _, x := range inputs {
			jobs = append(jobs, job{fn, []float64{x}})
			exprs = append(exprs, "Math."+fn+"("+render(x)+")")
		}
	}
	for _, fn := range []string{"min", "max"} {
		for _, p := range pairs {
			jobs = append(jobs, job{fn, p[:]})
			exprs = append(exprs, "Math."+fn+"("+render(p[0])+", "+render(p[1])+")")
		}
	}
	script := "const r = [" + strings.Join(exprs, ",") + "].map((v) => Object.is(v, -0) ? \"-0\" : String(v)); console.log(JSON.stringify(r));"
	out, err := exec.Command(node, "-e", script).Output()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	for i, j := range jobs {
		args := make([]Term, len(j.args))
		for k, a := range j.args {
			args[k] = Num(a)
		}
		term, ok := MathCall(j.name, args)
		if !ok {
			t.Fatalf("Math.%s not encoded", j.name)
		}
		x := Var("x", Float)
		res, err := s.Check(Query{Decls: []Decl{{"x", Float}}, Hyps: []Term{{S: "(= x " + term.S + ")", Sort: Bool}}, Goal: BoolLit(false), Observe: []Observed{{"x", x}}})
		if err != nil || res.Status != Disproved || len(res.Model) != 1 {
			t.Fatalf("%s: %+v %v", exprs[i], res, err)
		}
		if res.Model[0].Text != want[i] {
			t.Errorf("%s: z3 %s, node %s", exprs[i], res.Model[0].Text, want[i])
		}
	}
}

// TestStringLengthOfConcatIsDecided is the regression test for a bug where
// s.length was compared in floating point: z3 exhausted its resource limit
// on `"Hello, " + name` being non-empty.
func TestStringLengthOfConcatIsDecided(t *testing.T) {
	p, _ := predicate.Parse("s.length > 0", predicate.BaseString)
	name := Var("name", Str)
	res, err := solver(t).Check(Query{
		Decls: []Decl{{"name", Str}},
		Hyps:  []Term{ApplyPredicate(p, name)},
		Goal:  ApplyPredicate(p, Concat(StrLit("Hello, "), name)),
	})
	if err != nil || res.Status != Proved {
		t.Fatalf("expected proved, got %+v %v", res, err)
	}
	t2 := Var("t", Str)
	res, err = solver(t).Check(Query{
		Decls:   []Decl{{"name", Str}, {"t", Str}},
		Hyps:    []Term{ApplyPredicate(p, name), ApplyPredicate(p, t2)},
		Goal:    ApplyPredicate(p, Ite(Eq(name, t2), StrLit(""), name)),
		Observe: []Observed{{"name", name}, {"t", t2}},
	})
	if err != nil || res.Status != Disproved {
		t.Fatalf("expected a counterexample, got %+v %v", res, err)
	}
	if res.Model[0].Text != res.Model[1].Text {
		t.Fatalf("counterexample should have equal strings: %+v", res.Model)
	}
}

// TestRlimitYieldsUnknown verifies a tiny resource limit gives unknown with
// a reason, never a wrong answer.
func TestRlimitYieldsUnknown(t *testing.T) {
	s := solver(t)
	s.Rlimit = 1
	a, b := Var("a", Float), Var("b", Float)
	res, err := s.Check(Query{Decls: []Decl{{"a", Float}, {"b", Float}}, Goal: Compare(">=", Arith("*", a, b), Num(0))})
	if err != nil || res.Status != Unknown || !strings.Contains(res.Reason, "rlimit") {
		t.Fatalf("expected unknown (rlimit), got %+v %v", res, err)
	}
}

// TestRenderValueParsesModels verifies model values become JS text.
func TestRenderValueParsesModels(t *testing.T) {
	cases := map[string]string{
		"(_ -zero 11 53)": "-0",
		"(_ +oo 11 53)":   "Infinity",
		"(_ NaN 11 53)":   "NaN",
		"(fp #b0 #b01111111111 #x8000000000000)": "1.5",
		`"a""b\u{1f600}"`: strconv.Quote("a\"b\U0001F600"),
	}
	for in, want := range cases {
		es, err := parseSexprs(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := RenderValue(es[0]); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}
