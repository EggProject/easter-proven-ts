package analyze

import (
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestGeneratedNamesMeetNoNameOfTheProgram verifies that a file whose code writes the names that
// the plugin would generate for it gets other ones.
func TestGeneratedNamesMeetNoNameOfTheProgram(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "export {};\n")
	file := onlyFile(analyzer)
	first := newFileEdits(analyzer, file).prefix
	second := analyzer.editsOf(file, []string{first + checkHelper}).prefix
	third := analyzer.editsOf(file, []string{first + checkHelper, second + grewHelper}).prefix

	if first == second || second == third || first == third {
		test.Errorf("the prefixes %s, %s and %s are not three", first, second, third)
	}

	if kept := analyzer.editsOf(file, []string{settings.GeneratedNamePrefix}).prefix; kept != first {
		test.Errorf("a name that begins no generated one changes the prefix to %s", kept)
	}
}

// TestEveryNameLikeAGeneratedOneIsFound verifies that a name is found in every scope and in every
// spelling, and that a text is no name.
func TestEveryNameLikeAGeneratedOneIsFound(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
export function outer(): void {
  function __easterProvenTs_1(): void { return; }
  const \u005f_easterProvenTs_2 = "__easterProvenTs_3";
  void \u005f_easterProvenTs_2; __easterProvenTs_1();
}
`)

	names := analyzer.namesLikeGenerated()
	slices.Sort(names)

	if found := strings.Join(slices.Compact(names), " "); found != "__easterProvenTs_1 __easterProvenTs_2" {
		test.Errorf("found the names %s", found)
	}
}

// TestNoTypeHasTheNameOfAnotherHelper verifies that the helper of a type never gets a name that
// another part of the emitted code has: those begin with an underscore and end with no digit.
func TestNoTypeHasTheNameOfAnotherHelper(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "export {};\n")
	edits := newFileEdits(analyzer, onlyFile(analyzer))

	others := []string{
		checkHelper, failureHelper, describeHelper, isArrayHelper, resolvedHelper, sizeHelper, grewHelper, stepsHelper,
		callbackHelper, limitHelper, mostHelper, typedHelper, elementsHelper, countedHelper, targetHelper, mappedHelper,
		indexedHelper, byLengthHelper,
		comparedHelper, listIterator, iteratorKey, isViewHelper, heldName, countingName, walkedHelper, passesHelper,
		passingHelper, takenHelper, passedNote, descriptorHelper, prototypeHelper, keysHelper, placedHelper,
		patternHelper, bigIntegerHelper, changeHelper, upperHelper, lowerHelper, readableHelper, applyHelper,
		standsAtHelper, sharedHelper, startHelper, laterHelper, findHelper, markHelper, solveHelper, fitsHelper,
		newMapHelper, mapGetHelper, mapSetHelper, partsPrefix,
		strings.TrimPrefix(edits.stateName(), edits.prefix),
	}
	for _, other := range others {
		given := edits.uniqueName(other)
		edits.helpers[given] = new(shape)

		if slices.Contains(others, given) {
			test.Errorf("the type %s has the helper %s", other, given)
		}
	}
}

// TestHelpersReadUndefinedThatTheModuleHides verifies the text of undefined in a helper, where only
// a name of the module itself hides it.
func TestHelpersReadUndefinedThatTheModuleHides(test *testing.T) {
	test.Parallel()

	for source, want := range map[string]string{
		"const undefined = 1;\nexport const all = [undefined];\n":                              missingValue,
		"export function inner(): void {\n  const undefined = 1;\n  void [undefined, 1];\n}\n": undefinedText,
	} {
		analyzer := loaded(test, source)
		if got := newFileEdits(analyzer, onlyFile(analyzer)).missing(); got != want {
			test.Errorf("%s: got %s, want %s", source, got, want)
		}
	}
}

// TestATextStaysApartFromTheWordInFrontOfIt verifies the space in front of an insert.
func TestATextStaysApartFromTheWordInFrontOfIt(test *testing.T) {
	test.Parallel()

	const source = "export function one(): number { return(1); }\n"

	analyzer := loaded(test, source)
	edits := newFileEdits(analyzer, onlyFile(analyzer))
	behind := func(word string) int { return strings.Index(source, word) + len(word) }

	for _, asked := range []struct {
		text, want string
		position   int
	}{
		{position: behind("return"), text: checkHelper, want: " " + checkHelper},
		{position: behind("return("), text: checkHelper, want: checkHelper},
		{position: behind("return"), text: "((", want: "(("},
	} {
		if got := edits.apart(asked.position, asked.text); got != asked.want {
			test.Errorf("behind %q: got %q, want %q", source[:asked.position], got, asked.want)
		}
	}
}

// TestTheKeywordOfADeclarationIsNoText verifies the keyword in front of a pattern that moves into a
// loop: it comes from the syntax tree, whatever stands behind it.
func TestTheKeywordOfADeclarationIsNoText(test *testing.T) {
	test.Parallel()

	for source, want := range map[string]string{
		"for (const/*x */[a] of [[1]]) { void a; }": "const ",
		"for (let\n[a] of [[1]]) { void a; }":       "let ",
		"for (var[a] of [[1]]) { void a; }":         "var ",
	} {
		file := onlyFile(loaded(test, source+"\nexport {};\n"))

		loop := file.Statements.Nodes[settings.FirstElement]
		if loop.Kind != shimast.KindForOfStatement {
			test.Fatalf("no loop in %s", source)
		}

		if got := keywordOf(loop.AsForInOrOfStatement().Initializer); got != want {
			test.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}
