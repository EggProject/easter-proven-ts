package smt

import (
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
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

// TestRenderValueParsesModels verifies model values become JavaScript text.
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
		expressions, parseError := parseSymbolicExpressions(input)
		if parseError != nil {
			test.Fatal(parseError)
		}

		rendered := renderValue(expressions[firstElement])
		if rendered != want {
			test.Errorf("%s: got %s, want %s", input, rendered, want)
		}
	}
}
