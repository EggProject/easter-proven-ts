package smt

import (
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
