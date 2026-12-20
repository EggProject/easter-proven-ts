package predicate

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenvironment"
)

var library = []struct {
	name, source string
	base         Base
}{
	{"NonNegative", "n >= 0", BaseNumber},
	{"PositiveInt", "Number.isInteger(n) && n > 0", BaseNumber},
	{"NonEmptyString", "s.length > 0", BaseString},
	{"Percent", "n >= 0 && n <= 100", BaseNumber},
}

// TestParseAcceptsLibraryConditions verifies every condition shipped in
// @ts-contracts/types is inside the whitelisted grammar.
func TestParseAcceptsLibraryConditions(test *testing.T) {
	test.Parallel()

	for _, testCase := range library {
		predicate, testError := Parse(testCase.source, testCase.base)
		if testError != nil {
			test.Fatalf("%s: %v", testCase.name, testError)
		}

		if predicate.Root.Sort != SortBoolean {
			test.Fatalf("%s: not boolean", testCase.name)
		}
	}

	extra := []string{"-n < 0.5", "!(n === 1) || n !== 2", "(n + 1) * 2 / 4 - 3 >= 0", "Number.isFinite(n) && true"}
	for _, source := range extra {
		if _, testError := Parse(source, BaseNumber); testError != nil {
			test.Fatalf("%q: %v", source, testError)
		}
	}
}

// TestParseRejectsInjection verifies that anything outside the grammar is a
// parse error, so no predicate text can become executable code.
func TestParseRejectsInjection(test *testing.T) {
	test.Parallel()

	attacks := []string{
		"n > 0 || (globalThis.pwned = 1, true)",
		"n > 0; process.exit(1)",
		"n > 0 && eval(\"1\")",
		"n.constructor",
		"n[\"constructor\"]",
		"Number.parseFloat(n) > 0",
		"Number.constructor",
		"`${n}`",
		"\\u006e > 0",
		"n > 0 /* */",
		"n => n",
		"x > 0",
		"n = 1",
		"n == 1",
		"n % 2 === 0",
		"",
		"n >",
		"(n > 0",
		"n > 0)",
		"1.2.3 > n",
		"n.length > 0",
	}
	for _, source := range attacks {
		if _, testError := Parse(source, BaseNumber); testError == nil {
			test.Errorf("accepted %q", source)
		}
	}

	for _, source := range []string{"s > 0", "s.constructor", "s.length.constructor", "s === 1"} {
		if _, testError := Parse(source, BaseString); testError == nil {
			test.Errorf("accepted %q for a string contract", source)
		}
	}
}

var allowedJavaScriptTokens = map[string]bool{
	"typeof": true,
	"v":      true,
	"length": true,
	"true":   true,
	"false":  true,
	"number": true,
	"string": true,
}

// TestJSUsesNoGlobals verifies the generated runtime check references only
// the checked value, so patched globals or prototypes cannot change it.
func TestJavaScriptUsesNoGlobals(test *testing.T) {
	test.Parallel()

	identifier := regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

	for _, testCase := range library {
		predicate, _ := Parse(testCase.source, testCase.base)

		js := predicate.JavaScript("v")
		for _, identifier := range identifier.FindAllString(js, -1) {
			if !allowedJavaScriptTokens[identifier] {
				test.Errorf("%s: generated check %q references %q", testCase.name, js, identifier)
			}
		}
	}
}

// TestJSMatchesPredicateSemantics evaluates the generated check and the
// original condition in node for edge values and requires equal answers.
func TestJavaScriptMatchesPredicateSemantics(test *testing.T) {
	test.Parallel()

	node := testenvironment.Node(test)
	values := `[0, -0, 1, -1, 0.5, 1.5, 100, 100.5, 101, 2**53, NaN, Infinity, -Infinity, "", "a", "\u{1F600}", null, undefined, true, {}]`

	for _, testCase := range library {
		predicate, _ := Parse(testCase.source, testCase.base)
		guard := "typeof " + testCase.base.Binder() + ` === "` + testCase.base.String() + `"`
		script := `const values = ` + values + `;
const generated = (v) => ` + predicate.JavaScript("v") + `;
const reference = (` + testCase.base.Binder() + `) => ` + guard + ` && (` + testCase.source + `);
const out = values.map((x) => [String(x), generated(x), reference(x)]);
console.log(JSON.stringify(out));`

		out, testError := exec.Command(node, "-e", script).CombinedOutput()
		if testError != nil {
			test.Fatalf("%s: node failed: %v\n%s", testCase.name, testError, out)
		}

		var rows [][3]any
		if testError := json.Unmarshal(out, &rows); testError != nil {
			test.Fatalf("%s: %v\n%s", testCase.name, testError, out)
		}

		for _, right := range rows {
			if right[1] != right[2] {
				test.Errorf("%s(%v): generated %v, reference %v", testCase.name, right[0], right[1], right[2])
			}
		}
	}
}

// TestFormatIsCanonical verifies messages render the AST, not the source.
func TestFormatIsCanonical(test *testing.T) {
	test.Parallel()

	predicate, _ := Parse("  Number.isInteger( n )&&n>0 ", BaseNumber)
	if got := predicate.Format(); got != "Number.isInteger(n) && n > 0" {
		test.Fatalf("got %q", got)
	}

	if got := FormatNumber(1e21); got != "1e+21" {
		test.Fatalf("got %q", got)
	}

	if got := FormatNumber(1234567); got != "1234567" {
		test.Fatalf("got %q", got)
	}

	if !strings.Contains(FormatNumber(5e-324), "e-324") {
		test.Fatalf("got %q", FormatNumber(5e-324))
	}
}
