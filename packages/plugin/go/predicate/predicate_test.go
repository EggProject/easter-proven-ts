package predicate_test

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
)

// checkedName is the identifier that holds the checked value in the generated
// checks of these tests.
const checkedName = "value"

// allMatches asks a regular expression for every match.
const allMatches = -1

type libraryContract struct {
	name, source string
	base         predicate.Base
}

// library returns the conditions shipped in @easter-proven-ts/types.
func library(test *testing.T) []libraryContract {
	test.Helper()

	declared := testenvironment.LibraryContracts(test)
	contracts := make([]libraryContract, len(declared))

	for index, contract := range declared {
		var base predicate.Base

		switch contract.Base {
		case predicate.BaseNumber.String():
			base = predicate.BaseNumber
		case predicate.BaseString.String():
			base = predicate.BaseString
		default:
			test.Fatalf("%s has the unknown base %s", contract.Name, contract.Base)
		}

		contracts[index] = libraryContract{name: contract.Name, source: contract.Condition, base: base}
	}

	return contracts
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
// @easter-proven-ts/types is inside the whitelisted grammar.
func TestParseAcceptsLibraryConditions(test *testing.T) {
	test.Parallel()

	for _, testCase := range library(test) {
		parsed := mustParse(test, testCase.source, testCase.base)
		if parsed.Root.Sort != predicate.SortBoolean {
			test.Fatalf("%s: not boolean", testCase.name)
		}
	}

	extra := []string{
		"-value < 0.5",
		"!(value === 1) || value !== 2",
		"(value + 1) * 2 / 4 - 3 >= 0",
		"Number.isFinite(value) && true",
	}
	for _, source := range extra {
		mustParse(test, source, predicate.BaseNumber)
	}
}

// TestParseRejectsInjection verifies that anything outside the grammar is a
// parse error, so no predicate text can become executable code.
func TestParseRejectsInjection(test *testing.T) {
	test.Parallel()

	attacks := []string{
		"value > 0 || (globalThis.pwned = 1, true)",
		"value > 0; process.exit(1)",
		"value > 0 && eval(\"1\")",
		"value.constructor",
		"value[\"constructor\"]",
		"Number.parseFloat(value) > 0",
		"Number.constructor",
		"`${value}`",
		"\\u006e > 0",
		"value > 0 /* */",
		"value => value",
		"x > 0",
		"value = 1",
		"value == 1",
		"value % 2 === 0",
		"",
		"value >",
		"(value > 0",
		"value > 0)",
		"1.2.3 > value",
		"value.length > 0",
	}
	for _, source := range attacks {
		_, testError := predicate.Parse(source, predicate.BaseNumber)
		if testError == nil {
			test.Errorf("accepted %q", source)
		}
	}

	for _, source := range []string{"value > 0", "value.constructor", "value.length.constructor", "value === 1"} {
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
		"typeof":    true,
		checkedName: true,
		"length":    true,
		"true":      true,
		"false":     true,
		"number":    true,
		"string":    true,
	}
	identifierPattern := regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

	for _, testCase := range library(test) {
		generated := mustParse(test, testCase.source, testCase.base).JavaScript(checkedName)
		for _, identifier := range identifierPattern.FindAllString(generated, allMatches) {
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

	values := `[0, -0, 1, -1, 0.5, 1.5, -1.5, 100, 100.5, 101, 2**53 - 1, 2**53, -(2**53 - 1), -(2**53), ` +
		`Number.MAX_VALUE, -Number.MAX_VALUE, Number.MIN_VALUE, -Number.MIN_VALUE, NaN, Infinity, -Infinity, ` +
		`"", "a", "\u{1F600}", null, undefined, true, {}]`

	for _, testCase := range library(test) {
		for _, row := range evaluateInNode(test, testCase, values) {
			if row.Generated != row.Reference {
				test.Errorf(
					"%s(%v): generated %v, reference %v",
					testCase.name,
					row.Value,
					row.Generated,
					row.Reference,
				)
			}
		}
	}
}

// semanticsRow is the answer of the generated check and of the original
// condition for one value.
type semanticsRow struct {
	Generated any    `json:"generated"`
	Reference any    `json:"reference"`
	Value     string `json:"value"`
}

// evaluateInNode runs the generated check and the original condition of a
// contract in node on each of values, a JavaScript array literal.
func evaluateInNode(test *testing.T, testCase libraryContract, values string) []semanticsRow {
	test.Helper()

	parsed := mustParse(test, testCase.source, testCase.base)
	guard := "typeof " + predicate.Binder + ` === "` + testCase.base.String() + `"`
	script := `const values = ` + values + `;
const generated = (` + checkedName + `) => ` + parsed.JavaScript(checkedName) + `;
const reference = (` + predicate.Binder + `) => ` + guard + ` && (` + testCase.source + `);
const rows = values.map((value) =>
  ({ value: String(value), generated: generated(value), reference: reference(value) }));
console.log(JSON.stringify(rows));`

	command := exec.CommandContext(test.Context(), "node", "-")
	command.Stdin = strings.NewReader(script)

	output, nodeError := command.CombinedOutput()
	if nodeError != nil {
		test.Fatalf("%s: node failed: %v\n%s", testCase.name, nodeError, output)
	}

	var rows []semanticsRow

	decodeError := json.Unmarshal(output, &rows)
	if decodeError != nil {
		test.Fatalf("%s: %v\n%s", testCase.name, decodeError, output)
	}

	return rows
}

// TestFormatIsCanonical verifies messages render the AST, not the source.
func TestFormatIsCanonical(test *testing.T) {
	test.Parallel()

	formatted := mustParse(test, "  Number.isInteger( value )&&value>0 ", predicate.BaseNumber).Format()
	if formatted != "Number.isInteger(value) && value > 0" {
		test.Fatalf("got %q", formatted)
	}

	// The smallest number JavaScript prints in exponent form, a number it
	// prints in full, and the smallest positive double.
	const (
		firstExponentForm = 1e21
		wholeNumber       = 1234567
		smallestDouble    = 5e-324
	)

	renderings := map[float64]string{
		firstExponentForm: "1e+21",
		wholeNumber:       "1234567",
		smallestDouble:    "5e-324",
	}
	for number, want := range renderings {
		if rendered := predicate.FormatNumber(number); rendered != want {
			test.Errorf("FormatNumber(%v) = %q, want %q", number, rendered, want)
		}
	}
}
