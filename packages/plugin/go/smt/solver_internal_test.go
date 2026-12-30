package smt

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestRealsWouldWronglyProveAddSub documents why numbers are not encoded as
// Reals: over the reals z3 proves the false JavaScript identity.
func TestRealsWouldWronglyProveAddSub(test *testing.T) {
	test.Parallel()

	script := "(declare-const left Real)(declare-const right Real)" +
		"(assert (not (= (- (+ right left) right) left)))(check-sat)"

	output, runError := runScript(testenvironment.Z3(test), script)
	if runError != nil {
		test.Fatal(runError)
	}

	if strings.TrimSpace(output) != "unsat" {
		test.Fatalf("expected unsat over Reals, got %q", output)
	}
}

// TestRenderValueParsesModels verifies model values become JavaScript text. A
// surrogate pair becomes its one character. A lone surrogate stays an escape, and
// U+FFFD, which UTF-8 would hold in its place, is another text. A character that
// is not printable has an escape of JavaScript, not \a or \U000e0001 of Go.
func TestRenderValueParsesModels(test *testing.T) {
	test.Parallel()

	cases := map[string]string{
		"(_ -zero 11 53)":                        "-0",
		"(_ +oo 11 53)":                          "Infinity",
		"(_ NaN 11 53)":                          "NaN",
		"(fp #b0 #b01111111111 #x8000000000000)": "1.5",
		`"a""b\u{d83d}\u{de00}"`:                 strconv.Quote("a\"b\U0001F600"),
		`"\u{d880}\u{dc00}\u{e9}"`:               strconv.Quote("\U00030000\u00e9"),
		`"a\u{d800}b\u{fffd}"`:                   `"a\ud800b` + "\ufffd\"",
		`"\u{de00}\u{d83d}"`:                     `"\ude00\ud83d"`,
		`"\u{d83d}\u{d83d}\u{de00}"`:             `"\ud83d` + "\U0001F600\"",
		`"\u{7}\u{0}\u{a}\u{5c}a"`:               `"\u0007\x00\n\\a"`,
		`"\u{db40}\u{dc01}"`:                     `"\udb40\udc01"`,
		`(str.++ "b" (str.power "a" 90071992))`:  `"b" + "a".repeat(90071992)`,
		`(seq.unknown "b")`:                      "?",
	}
	for input, want := range cases {
		expressions, parseError := parseSymbolicExpressions(input)
		if parseError != nil {
			test.Fatal(parseError)
		}

		rendered := renderValue(expressions[settings.FirstElement])
		if rendered != want {
			test.Errorf("%s: got %s, want %s", input, rendered, want)
		}
	}
}

// TestSolverRunsWithAnEmptyEnvironment verifies that no variable of the
// environment of the plugin reaches the solver: a script in place of z3
// prints a variable the test sets and HOME, and prints nothing.
func TestSolverRunsWithAnEmptyEnvironment(test *testing.T) {
	if runtime.GOOS == "windows" {
		test.Skip("the probe is a shell script")
	}

	test.Setenv("EASTER_PROVEN_TS_ENVIRONMENT_PROBE", "leaked")

	probe := filepath.Join(test.TempDir(), "z3")

	//nolint:gosec // the probe stands in for z3, so it must be executable
	writeError := os.WriteFile(
		probe,
		[]byte("#!/bin/sh\nprintf '%s%s' \"$EASTER_PROVEN_TS_ENVIRONMENT_PROBE\" \"$HOME\"\n"),
		settings.PrivateExecutableMode,
	)
	if writeError != nil {
		test.Fatal(writeError)
	}

	output, runError := runScript(probe, "")
	if runError != nil {
		test.Fatal(runError)
	}

	if output != "" {
		test.Fatalf("the solver saw the environment: %q", output)
	}
}

// solverThatCounts stands in for z3: it proves everything, and notes each run in a file
// beside it.
func solverThatCounts(test *testing.T) *Solver {
	test.Helper()

	if runtime.GOOS == "windows" {
		test.Skip("the probe is a shell script")
	}

	probe := filepath.Join(test.TempDir(), "z3")

	//nolint:gosec // the probe stands in for z3, so it must be executable
	writeError := os.WriteFile(
		probe, []byte("#!/bin/sh\necho run >> \"$0.runs\"\necho unsat\n"), settings.PrivateExecutableMode,
	)
	if writeError != nil {
		test.Fatal(writeError)
	}

	return &Solver{open: nil, answers: nil, Path: probe, Rlimit: settings.TestResourceLimit}
}

// TestTheSameQuestionRunsTheSolverOnce verifies that the solver keeps its answers: the
// functions of a program that have the same shape ask the same questions. Another question
// gets an answer of its own.
func TestTheSameQuestionRunsTheSolverOnce(test *testing.T) {
	test.Parallel()

	const known, other = "known", "other"

	solver := solverThatCounts(test)

	for _, goal := range []string{known, known, other, known} {
		result, checkError := solver.Check(&Query{
			Declarations: nil, Hypotheses: nil, Observe: nil, Limit: settings.EmptyLength,
			Goal: Variable(goal, Boolean),
		})
		if checkError != nil || result.Status != Proved {
			test.Fatalf("got %v and %v, want an answer", result, checkError)
		}
	}

	text, readError := os.ReadFile(solver.Path + ".runs")
	if readError != nil {
		test.Fatal(readError)
	}

	const different = 2
	if runs := strings.Count(string(text), "run"); runs != different {
		test.Fatalf("the solver ran %d times, want %d", runs, different)
	}
}

// TestMemoryLimitYieldsUnknown verifies that a query that needs more memory than
// its limit is undecided with a reason, and no error. z3 needs more than one
// megabyte for every query.
func TestMemoryLimitYieldsUnknown(test *testing.T) {
	test.Parallel()

	const limit, exhausted = "(set-option :memory_max_size %d)", 1

	solver := Solver{
		open: nil, answers: nil, Path: testenvironment.Z3(test), Rlimit: settings.TestResourceLimit,
	}
	left := Variable("left", Float)
	query := &Query{
		Declarations: []Declaration{{Name: left.Text, Sort: Float}},
		Hypotheses:   nil,
		Goal:         Compare(settings.GreaterOrEqual, left, Number(settings.Zero)),
		Observe:      nil, Limit: settings.EmptyLength,
	}
	script := solver.Script(query)
	limited := strings.Replace(
		script, fmt.Sprintf(limit, settings.MemoryLimit), fmt.Sprintf(limit, exhausted), singleTerm,
	)

	if limited == script {
		test.Fatal("the script has no limit of the memory")
	}

	output, runError := runScript(solver.Path, limited)
	if runError != nil {
		test.Fatal(runError)
	}

	for name, parse := range map[string]func() (Result, error){
		"query":  func() (Result, error) { return parseOutput(output, query) },
		"clause": func() (Result, error) { return parseHornOutput(output) },
	} {
		result, parseError := parse()
		if parseError != nil || result.Status != Unknown || result.Reason != memoryReason {
			test.Errorf("%s: expected unknown because of the memory, got %+v, %v", name, result, parseError)
		}
	}
}
