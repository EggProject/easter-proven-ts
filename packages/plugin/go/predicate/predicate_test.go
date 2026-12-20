package predicate_test

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenvironment"
	"github.com/ts-contracts/plugin/predicate"
)

type libraryContract struct {
	name, source string
	base         predicate.Base
}

// library returns the conditions shipped in @ts-contracts/types.
func library() []libraryContract {
	return []libraryContract{
		{name: "NonNegative", source: "Number.isFinite(n) && n >= 0", base: predicate.BaseNumber},
		{name: "PositiveInt", source: "Number.isInteger(n) && n > 0", base: predicate.BaseNumber},
		{name: "NonEmptyString", source: "s.length > 0", base: predicate.BaseString},
		{name: "Percent", source: "n >= 0 && n <= 100", base: predicate.BaseNumber},
	}
}

func mustParse(test *testing.T, source string, base predicate.Base) *predicate.Predicate {
	test.Helper()

	parsed, parseError := predicate.Parse(source, base)
	if parseError != nil {
		test.Fatalf("%q: %v", source, parseError)
	}

	return parsed
}

// TestParseAcceptsLibraryConditions verifies every condition shipped in
// @ts-contracts/types is inside the whitelisted grammar.
func TestParseAcceptsLibraryConditions(test *testing.T) {
	test.Parallel()

	for _, testCase := range library() {
		parsed := mustParse(test, testCase.source, testCase.base)
		if parsed.Root.Sort != predicate.SortBoolean {
			test.Fatalf("%s: not boolean", testCase.name)
		}
	}

	extra := []string{"-n < 0.5", "!(n === 1) || n !== 2", "(n + 1) * 2 / 4 - 3 >= 0", "Number.isFinite(n) && true"}
	for _, source := range extra {
		mustParse(test, source, predicate.BaseNumber)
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
		_, testError := predicate.Parse(source, predicate.BaseNumber)
		if testError == nil {
			test.Errorf("accepted %q", source)
		}
	}

	for _, source := range []string{"s > 0", "s.constructor", "s.length.constructor", "s === 1"} {
		_, testError := predicate.Parse(source, predicate.BaseString)
		if testError == nil {
			test.Errorf("accepted %q for a string contract", source)
		}
	}
}

// TestJavaScriptUsesNoGlobals verifies the generated runtime check references only
// the checked value, so patched globals or prototypes cannot change it.
func TestJavaScriptUsesNoGlobals(test *testing.T) {
	test.Parallel()

	allowed := map[string]bool{
		"typeof": true,
		"value":  true,
		"length": true,
		"true":   true,
		"false":  true,
		"number": true,
		"string": true,
	}
	identifierPattern := regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

	for _, testCase := range library() {
		generated := mustParse(test, testCase.source, testCase.base).JavaScript("value")
		for _, identifier := range identifierPattern.FindAllString(generated, -1) {
			if !allowed[identifier] {
				test.Errorf("%s: generated check %q references %q", testCase.name, generated, identifier)
			}
		}
	}
}

// TestJavaScriptMatchesPredicateSemantics evaluates the generated check and the
// original condition in node for edge values and requires equal answers.
func TestJavaScriptMatchesPredicateSemantics(test *testing.T) {
	test.Parallel()

	testenvironment.Node(test)

	values := `[0, -0, 1, -1, 0.5, 1.5, 100, 100.5, 101, 2**53, NaN, Infinity, -Infinity, ` +
		`"", "a", "\u{1F600}", null, undefined, true, {}]`

	for _, testCase := range library() {
		parsed := mustParse(test, testCase.source, testCase.base)
		guard := "typeof " + testCase.base.Binder() + ` === "` + testCase.base.String() + `"`
		script := `const values = ` + values + `;
const generated = (value) => ` + parsed.JavaScript("value") + `;
const reference = (` + testCase.base.Binder() + `) => ` + guard + ` && (` + testCase.source + `);
const rows = values.map((value) => [String(value), generated(value), reference(value)]);
console.log(JSON.stringify(rows));`

		command := exec.CommandContext(test.Context(), "node", "-")
		command.Stdin = strings.NewReader(script)

		output, nodeError := command.CombinedOutput()
		if nodeError != nil {
			test.Fatalf("%s: node failed: %v\n%s", testCase.name, nodeError, output)
		}

		var rows [][3]any

		decodeError := json.Unmarshal(output, &rows)
		if decodeError != nil {
			test.Fatalf("%s: %v\n%s", testCase.name, decodeError, output)
		}

		for _, row := range rows {
			if row[1] != row[2] {
				test.Errorf("%s(%v): generated %v, reference %v", testCase.name, row[0], row[1], row[2])
			}
		}
	}
}

// TestFormatIsCanonical verifies messages render the AST, not the source.
func TestFormatIsCanonical(test *testing.T) {
	test.Parallel()

	formatted := mustParse(test, "  Number.isInteger( n )&&n>0 ", predicate.BaseNumber).Format()
	if formatted != "Number.isInteger(n) && n > 0" {
		test.Fatalf("got %q", formatted)
	}

	large := predicate.FormatNumber(1e21)
	if large != "1e+21" {
		test.Fatalf("got %q", large)
	}

	whole := predicate.FormatNumber(1234567)
	if whole != "1234567" {
		test.Fatalf("got %q", whole)
	}

	if !strings.Contains(predicate.FormatNumber(5e-324), "e-324") {
		test.Fatalf("got %q", predicate.FormatNumber(5e-324))
	}
}
