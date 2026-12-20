package analyze_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// helperMarker starts the generated check helpers, which the plugin appends
// after the rewritten source on lines of their own.
const helperMarker = "\nfunction __easterProvenTs_"

// everyMatch asks regexp for every match, not a limited number of them.
const everyMatch = -1

// oneModule is the number of rewritten modules of a test source.
const oneModule = 1

// helperDefinition matches the generated name of a check helper: the prefix,
// the hash of the file name and the name of the checked type, or of a shared
// helper.
var helperDefinition = regexp.MustCompile(
	`^__easterProvenTs_[0-9a-f]{8}_(NonNegative|PositiveInt|NonEmptyString|Percent|number|_check|_failure|_describe|` +
		`Item|ArrayOfItem|Tuple|MapOfNonEmptyStringToNonNegative|SetOfNonEmptyString|LiteralOrUndefined|Literal|` +
		`Undefined)$`,
)

var (
	stringLiteral   = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	startsWithDigit = regexp.MustCompile(`^\d`)
	// word matches a number or an identifier, scanning from the left, so the e of 1e21
	// belongs to the number and is not read as an identifier.
	word = regexp.MustCompile(`\d[0-9A-Za-z_.]*|[A-Za-z_$][A-Za-z0-9_$]*`)
)

// isAllowedWord reports whether token may appear in the emitted runtime helper
// outside string literals: a JavaScript keyword or built-in, a name the plugin
// generates, or a helper name. Every one is written out in full. An abbreviation
// fails the test, so a new name has to be a full word and be added on purpose.
func isAllowedWord(token string) bool {
	allowed := []string{
		"function", "const", "let", "if", "for", "of", "return", "throw", "new", "typeof", "true", "false",
		"null", "undefined", "any", "unknown", "string", "number", "object",
		"RangeError", "JSON", "stringify", "name", "length", "get", "entries", "has", "values",
		"value", "checked", "violation", "check", "failure", "label", "path", "location", "index", "entry",
		"element",
	}

	return slices.Contains(allowed, token) || helperDefinition.MatchString(token)
}

// isNumber reports whether a token of the word expression is a number.
func isNumber(token string) bool { return startsWithDigit.MatchString(token) }

// emittedModule analyses one source and returns the text of its only rewritten module.
func emittedModule(test *testing.T, source string) string {
	test.Helper()

	result := analyzeResult(test, source)
	if len(result.Rewritten) != oneModule {
		test.Fatalf("want one rewritten module, got %d", len(result.Rewritten))
	}

	for _, text := range result.Rewritten {
		return text
	}

	return ""
}

// TestEmittedHelperUsesOnlyFullWords fails when any identifier of the emitted
// runtime helper is not in the allow list, so an abbreviation cannot return.
func TestEmittedHelperUsesOnlyFullWords(test *testing.T) {
	test.Parallel()

	text := emittedModule(test, `
type Item = { readonly price: NonNegative; readonly note?: NonEmptyString };
export function total(price: NonNegative, quantity: PositiveInt, label: NonEmptyString, share: Percent): NonNegative {
  return price * quantity + share + label.length;
}
export function count(
  items: readonly Item[],
  pair: readonly [Percent, PositiveInt],
  prices: ReadonlyMap<NonEmptyString, NonNegative>,
  labels: ReadonlySet<NonEmptyString>,
  status: "open" | undefined,
): number {
  return items.length;
}
`)

	_, helpers, found := strings.Cut(text, helperMarker)
	if !found {
		test.Fatalf("no check helper in the emitted module:\n%s", text)
	}

	withoutLiterals := stringLiteral.ReplaceAllString(helpers, `""`)
	for _, token := range word.FindAllString(withoutLiterals, everyMatch) {
		if !isNumber(token) && !isAllowedWord(token) {
			test.Errorf("emitted helper identifier %q is not an allowed full word", token)
		}
	}
}

// TestEmittedHelperNamesAreSpelledOut pins the text the plugin prints for
// users: the helper prefix and the violation message prefix carry the repository
// name.
func TestEmittedHelperNamesAreSpelledOut(test *testing.T) {
	test.Parallel()

	text := emittedModule(test, `
export function double(amount: NonNegative): NonNegative { return amount > 1e300 ? 0 : amount * 2; }
`)

	for _, want := range []string{
		"__easterProvenTs_",
		`"[easter-proven-ts] " + failure`,
		`"contract " + label + " violated at "`,
		`"NonNegative (Number.isFinite(value) && value >= 0)"`,
	} {
		if !strings.Contains(text, want) {
			test.Errorf("emitted module does not contain %q:\n%s", want, text)
		}
	}
}
