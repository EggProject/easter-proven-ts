package analyze_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// helperMarker starts the generated check helpers, which the plugin appends
// after the rewritten source on lines of their own.
const helperMarker = "\nfunction __easterProvenTs_"

// entriesName is a method of Map, and what the checks of recursive types remember.
const entriesName = "entries"

// oneModule is the number of rewritten modules of a test source.
const oneModule = 1

// helperDefinition matches the generated name of a check helper: the prefix,
// the hash of the path in the project and of the text, and the name of the checked type, or of a
// shared helper.
var helperDefinition = regexp.MustCompile(
	`^__easterProvenTs_[0-9a-f]{8}_(PositiveOrZeroNumber|PositiveInteger|NonEmptyString|Percent|number|` +
		`_check|_failure|_describe|Item|ArrayOfItem|Tuple|MapOfNonEmptyStringToPositiveOrZeroNumber|` +
		`SetOfNonEmptyString|LiteralOrUndefined|Literal|Undefined|_isArray|_checkResolved|Tree|Leaf|TreeOrLeaf|` +
		`ArrayOfTreeOrLeaf|_partsOf(Tree|Leaf|TreeOrLeaf|ArrayOfTreeOrLeaf)|_start|` +
		`_later|_find|_mark|_fits|BigInt|Date|Pattern|RegExp|_apply|_isBigInteger|_isReadable|_matches|` +
		`_readDate|_readRegExp|_standsAt|_solve|_Map|_mapGet|_mapSet|_(isArray|Map|mapGet|mapSet)Kept)$`,
)

// isArrayCapture matches the statement that captures Array.isArray when the
// module loads.
var isArrayCapture = regexp.MustCompile(
	`var (__easterProvenTs_[0-9a-f]{8}__isArray)Kept: \(\(value: unknown\) => value is any\[\]\) \| undefined = ` +
		`globalThis\.Array\.isArray; function `)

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
		functionWord, "const", "let", "var", "is", "if", "for", "of", "return", "throw", "new", "typeof", "true",
		"false", "null", "undefined", "any", "unknown", "string", "number", "object",
		"RangeError", "JSON", "stringify", "name", "length", "get", "has", "values",
		"value", "checked", "violation", "check", "failure", "label", "path", "location", "index", "entry",
		"element", "Array", "isArray", "async", "await", "rounds", "size",
		"visited", entriesName, "first", "end", "next", "added", "helper", "holds", "isTried", "solving",
		"while", "else", "void", "boolean", "break", "continue", "members", "fitting", "part", "whole", "waiting",
		"asked", "askedBy", "asking", "failed", "current", "Function", "prototype", "call", "bind", "Map", "set",
		"globalThis", "base", "catch", "digit", "digits", "found", "isLast", "kind", "parts", "place", "places",
		"position", "read", "readonly", "start", "stop", "text", "try",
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
type Item = { readonly price: PositiveOrZeroNumber; readonly note?: NonEmptyString };
export function total(
  price: PositiveOrZeroNumber,
  quantity: PositiveInteger,
  label: NonEmptyString,
  share: Percent,
): PositiveOrZeroNumber {
  return price * quantity + share + label.length;
}
export function count(
  items: readonly Item[],
  pair: readonly [Percent, PositiveInteger],
  prices: ReadonlyMap<NonEmptyString, PositiveOrZeroNumber>,
  labels: ReadonlySet<NonEmptyString>,
  status: "open" | undefined,
): number {
  return items.length;
}
interface Leaf { readonly price: PositiveOrZeroNumber; readonly tree?: Tree }
interface Tree { readonly parts: readonly (Tree | Leaf)[] }
export function parts(tree: Tree): number { return tree.parts.length; }
export function labelled(
  code: `+"`id-${number}`"+`,
  amount: bigint,
  day: Date,
  pattern: RegExp,
): number {
  return code.length;
}
export async function resolved(price: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> { return price; }
`)

	_, helpers, found := strings.Cut(text, helperMarker)
	if !found || !strings.Contains(helpers, "_checkResolved(") || !strings.Contains(helpers, "_fits(") {
		test.Fatalf("no check helper, checkResolved helper or check of a recursive union:\n%s", text)
	}

	capture := isArrayCapture.FindString(text)
	if capture == "" {
		test.Fatalf("no capture of Array.isArray in the emitted module:\n%s", text)
	}

	// The marker goes back in front: without it the first name is only its hash and the
	// rest, and a hash that starts with a letter is no number and no full word.
	withoutLiterals := stringLiteral.ReplaceAllString(capture+helperMarker+helpers, `""`)
	for _, token := range word.FindAllString(withoutLiterals, settings.EveryMatch) {
		if !isNumber(token) && !isAllowedWord(token) {
			test.Errorf("emitted helper identifier %q is not an allowed full word", token)
		}
	}
}

// emittedInItsFolder is the output of a project with one file, which gets a folder of its own.
func emittedInItsFolder(test *testing.T, source string) string {
	test.Helper()

	messages, result := runProject(test, temporaryProject{
		files: map[string]string{mainFile: source}, links: nil, options: nil, roots: nil, exclude: nil,
	})
	expectMessages(test, messages)

	return strings.Join(slices.Collect(maps.Values(result.Rewritten)), lineEnd)
}

// TestTheOutputDoesNotDependOnTheFolder builds one source in two folders: the names of the
// helpers are made from the path inside the project and from the text, so the output is the same.
func TestTheOutputDoesNotDependOnTheFolder(test *testing.T) {
	test.Parallel()

	const source = "export function total(price: number): number { return price; }\n"

	first, second := emittedInItsFolder(test, source), emittedInItsFolder(test, source)
	if !strings.Contains(first, helperMarker) || first != second {
		test.Errorf("the output differs between two folders:\n%s\n%s", first, second)
	}
}

// TestTwoProjectsShareNoHelper builds two projects whose files have the same path and an Item each.
// Neither file is a module, so on one page the second Item would replace the check of the first.
func TestTwoProjectsShareNoHelper(test *testing.T) {
	test.Parallel()

	helpers := regexp.MustCompile(`__easterProvenTs_[0-9a-f]{8}`)
	first := helpers.FindString(emittedInItsFolder(test,
		"interface Item { price: number }\nfunction priceOf(item: Item): number { return item.price; }\n"))
	second := helpers.FindString(emittedInItsFolder(test,
		"interface Item { name: string }\nfunction nameOf(item: Item): string { return item.name; }\n"))

	if first == "" || first == second {
		test.Errorf("two projects have helpers with the same names: %q and %q", first, second)
	}
}

// TestEmittedHelperNamesAreSpelledOut pins the text the plugin prints for
// users: the helper prefix and the violation message prefix carry the repository
// name.
func TestEmittedHelperNamesAreSpelledOut(test *testing.T) {
	test.Parallel()

	text := emittedModule(test, `
export function double(amount: PositiveOrZeroNumber): PositiveOrZeroNumber { return amount > 1e300 ? 0 : amount * 2; }
`)

	for _, want := range []string{
		"__easterProvenTs_",
		`"[easter-proven-ts] " + failure`,
		`"contract " + label + " violated at "`,
		`"PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)"`,
	} {
		if !strings.Contains(text, want) {
			test.Errorf("emitted module does not contain %q:\n%s", want, text)
		}
	}
}

// TestArrayCheckCapturesIsArrayAfterTheDirectives fails when the capture of
// Array.isArray is not the first statement after the directive prologue: a
// check that runs while the module loads needs it, and a directive such as
// "use client" must stay first.
func TestArrayCheckCapturesIsArrayAfterTheDirectives(test *testing.T) {
	test.Parallel()

	result := analyzeModule(test, "\"use client\";\n"+libraryImport+
		"export function count(values: readonly PositiveOrZeroNumber[]): number { return values.length; }\n",
		&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit})

	text := ""
	for _, rewritten := range result.Rewritten {
		text = rewritten
	}

	directive, rest, found := strings.Cut(text, "\n")
	if !found || !strings.HasPrefix(directive, `"use client";`) {
		test.Fatalf("the directive is not first:\n%s", text)
	}

	if !strings.HasPrefix(rest, isArrayCapture.FindString(rest)) || isArrayCapture.FindString(rest) == "" {
		test.Errorf("the capture of Array.isArray does not start the first statement:\n%s", text)
	}
}

// The places of a pattern are matched with it, so no helper stands in the output for one alone.
func TestAPatternHasOneHelper(test *testing.T) {
	test.Parallel()

	result := analyzeModule(test, "export function shout(name: `${Uppercase<string>}-1`): string { return name; }\n",
		&smt.Solver{Path: testenvironment.Z3(test), Rlimit: settings.ResourceLimit})

	for _, rewritten := range result.Rewritten {
		if strings.Contains(rewritten, "_Pattern2") {
			test.Errorf("a place of the pattern has a helper of its own:\n%s", rewritten)
		}
	}
}
