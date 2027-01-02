package analyze_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// chosenTypes are two types of one object: what is written through Item can
	// break the condition of Good.
	chosenTypes = `
interface Good { price: PositiveOrZeroNumber }
interface Item { price: number }
`
	lineEnd = "\n"
	// programSign begins the line with the name of a program in testdata.
	programSign = "=== "
	// wantSign begins a line with a text that a message of the program has.
	wantSign = "want: "
)

// expectPrograms analyses every program of a file in testdata on its own and
// looks for each text it wants among all its messages. A program that wants
// none gets no message. One whose name begins with Jsx is a file with JSX.
func expectPrograms(test *testing.T, file string) {
	test.Helper()

	written, readError := fs.ReadFile(os.DirFS("testdata"), file)
	if readError != nil {
		test.Fatal(readError)
	}

	_, rest, _ := strings.Cut(string(written), programSign)
	if rest == "" {
		test.Fatalf("%s has no program", file)
	}

	for rest != "" {
		var program string

		program, rest, _ = strings.Cut(rest, lineEnd+programSign)

		runProgram(test, program)
	}
}

// runProgram is the test of one program with its name.
func runProgram(test *testing.T, program string) {
	test.Helper()

	name, source, found := strings.Cut(program, lineEnd)
	if !found {
		test.Fatalf("a program without a source: %q", program)
	}

	test.Run(name, func(test *testing.T) {
		test.Parallel()

		module := mainModule
		if strings.HasPrefix(name, "Jsx") {
			module = mainWithElements
		}

		expectProgram(test, module, source)
	})
}

// expectProgram analyses the source of one program, a module of that name, which begins with the texts
// it wants.
func expectProgram(test *testing.T, module, source string) {
	test.Helper()

	var wanted []string

	for strings.HasPrefix(source, wantSign) {
		line, rest, _ := strings.Cut(source, lineEnd)
		wanted, source = append(wanted, strings.TrimPrefix(line, wantSign)), rest
	}

	messages := projectMessages(test, []moduleFile{{name: module, text: libraryImport + chosenTypes + source}})
	if len(wanted) == settings.EmptyLength {
		expectMessages(test, messages)
	}

	found := strings.Join(messages, lineEnd)

	for _, want := range wanted {
		if !strings.Contains(found, want) {
			test.Errorf("%q is not found: %s", want, found)
		}
	}
}

// TestChosenObjectIsChangedThroughItsWeakerType verifies that an object chosen
// by a condition, a key, a default or a call loses its facts when a function
// can write to it through a type without the condition.
func TestChosenObjectIsChangedThroughItsWeakerType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "chosen-objects.txt")
}

// TestObjectInsideALiteralArgument verifies that an object inside a literal
// that is passed to a function loses its facts when the function changes it.
func TestObjectInsideALiteralArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-in-literal-arguments.txt")
}

// TestElementsWrittenIntoAChosenList verifies that what is put into a list
// that is chosen among several fulfils the condition of its elements.
func TestElementsWrittenIntoAChosenList(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "elements-of-chosen-lists.txt")
}

// TestElementsWrittenIntoAFieldOfThis verifies that the annotations show what is
// put into a list that the prover does not know: a field of this, a value of a
// Map or of a Record.
func TestElementsWrittenIntoAFieldOfThis(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "elements-of-unknown-lists.txt")
}

// TestExposureOnOnePath verifies that a write through another name on one path
// ends what is known after both, and not what is known on the other one.
func TestExposureOnOnePath(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "exposure-on-one-path.txt")
}

// TestListsUnderKeys verifies that what is stored under the keys of a record
// keeps the conditions of its declared type.
func TestListsUnderKeys(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "lists-under-keys.txt")
}

// TestWritesWithAComputedKey verifies that a value written with a key that is
// computed fulfils the condition of every field the key can name.
func TestWritesWithAComputedKey(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "computed-keys.txt")
}

// TestOneObjectInTwoPartsOfAValue verifies that a value does not leave a
// function with one object in two parts, where a write through one part can
// break the condition of the other.
func TestOneObjectInTwoPartsOfAValue(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "one-object-in-two-parts.txt")
}

// TestObjectsBesideOneThatIsGivenAway verifies that a variable keeps its facts
// when another object is given to code that can change it, unless its object can
// be in the other one.
func TestObjectsBesideOneThatIsGivenAway(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-given-away.txt")
}

// TestValuesInACapturedContainer verifies that a function that runs later knows
// what it stored in an object it captured, under every name of that object.
func TestValuesInACapturedContainer(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "captured-containers.txt")
}

// TestNamesOfAnotherTypeThanTheirObject verifies that a function that names an
// object is seen to hold it, also when the type of the name shows a number or a
// text there.
func TestNamesOfAnotherTypeThanTheirObject(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "names-of-another-type.txt")
}

// TestPackagesAsObjects verifies that a constant that is not exported stays
// trusted when a package is taken as an object.
func TestPackagesAsObjects(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "packages-as-objects.txt")
}

// TestObjectsBehindTheTypeOfAClass verifies that a method called through a class
// is not taken for the one that the class declares where an object that no class
// of the project made can stand behind the type.
func TestObjectsBehindTheTypeOfAClass(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-behind-a-class.txt")
}

// TestWorkGoesOnAfterAFailure verifies that a function that was started keeps
// its object when the wait for it ends with the failure of something else.
func TestWorkGoesOnAfterAFailure(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "failures-of-started-work.txt")
}

// TestArgumentBehindASpreadReachesEveryParameter verifies that an argument
// behind an array whose length is not known can reach each parameter after it.
func TestArgumentBehindASpreadReachesEveryParameter(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "arguments-behind-a-spread.txt")
}

// TestValuesUnderKeysAreChangedThroughOtherNames verifies that an object under a
// key of a Record or an index signature is not taken as one that keeps its type
// after another name of it allowed a write that breaks it.
func TestValuesUnderKeysAreChangedThroughOtherNames(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "values-under-keys.txt")
}

// TestPartsOfALiteralAreSharedWithTheirCopies verifies that a spread and a
// pattern give another name of the objects that a literal holds.
func TestPartsOfALiteralAreSharedWithTheirCopies(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "parts-of-a-literal.txt")
}

// TestAWriteUnderAKeyFitsEveryNameOfIt verifies that a value under a key that can
// have several names fits the field and the index signature.
func TestAWriteUnderAKeyFitsEveryNameOfIt(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "keys-of-several-names.txt")
}

// TestFactsOfEveryElement verifies that a condition of every element of a list holds
// for the elements of the lists it spreads, and that a condition that reads another
// element of the same list ends.
func TestFactsOfEveryElement(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "facts-of-every-element.txt")
}

// TestAValueBrokenBeforeALoopIsReported verifies that the type of a place says nothing about its
// value in a loop when the value before the loop breaks it: together they would prove everything.
func TestAValueBrokenBeforeALoopIsReported(test *testing.T) {
	test.Parallel()

	expectPrograms(test, "values-broken-before-a-loop.txt")
}

// TestCounterexamplesOfLoops verifies that a disproof of a loop names a run that
// exists: with every iteration it takes, and with no state of another loop.
func TestCounterexamplesOfLoops(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "counterexamples-of-loops.txt")
}

// TestLoopsThatAreNotReached verifies that the invariant of a loop says nothing about a
// run that takes another path, and nothing at all when no run reaches the loop.
func TestLoopsThatAreNotReached(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "loops-that-are-not-reached.txt")
}

// TestAPassOfALoopSeesWhatTheOneBeforeChanged verifies that an object that the
// end of a loop changes through a weaker type is not proven at the start of it.
func TestAPassOfALoopSeesWhatTheOneBeforeChanged(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "changed-by-the-pass-before.txt")
}

// TestUnknownValuesInARing verifies that an unknown value that can be a part of
// what holds it is exposed once.
func TestUnknownValuesInARing(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "unknown-values-in-a-ring.txt")
}

// TestADisposalEndsWhatIsKnown verifies that what a using declaration runs at the end
// of a block ends what is known, in every kind of block.
func TestADisposalEndsWhatIsKnown(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "disposed-at-the-end.txt")
}

// TestElementsOfSpreadLists verifies that an element of an array literal is one of its
// values or one of a spread list, and that the other lists can be empty.
func TestElementsOfSpreadLists(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "elements-of-spread-lists.txt")
}

// TestTypesThatReferToThemselves verifies that an intersection of a type with a Record
// inside that type asks for all of its fields.
func TestTypesThatReferToThemselves(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-refer-to-themselves.txt")
}

// TestFunctionsPutIntoTheLibrary verifies that a call of a function of the library that
// the project replaced ends what is known, however it was put there.
func TestFunctionsPutIntoTheLibrary(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-put-into-the-library.txt")
}

// TestFieldsBehindASpread verifies that a spread can write fields that the type of its
// object does not show.
func TestFieldsBehindASpread(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-behind-a-spread.txt")
}

// TestFieldsOfConditionalTypes verifies that a type which is not written out until somebody
// asks for its fields hides none of them.
func TestFieldsOfConditionalTypes(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-of-conditional-types.txt")
}

// TestMembersOfPackages verifies that only a type that can stand for an object of a package
// with a value among its members has a getter of the package.
func TestMembersOfPackages(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "members-of-packages.txt")
}

// TestNamesOfAKey verifies that the type of a key names a field only where every value of
// the key does.
func TestNamesOfAKey(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "names-of-a-key.txt")
}

// TestFunctionsThatGiveThemselvesAway verifies that a function expression which uses its
// own name other than by calling it holds what it captured after the call returned, and
// that the name alone does not run a generator to its end.
func TestFunctionsThatGiveThemselvesAway(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-that-give-themselves-away.txt")
}

// TestCallbacksThatRunAtOnce verifies that a function is over with the call that gets it
// only as a callback which the standard library runs, also under its own name, not as
// another argument, as a callback of a method that the project puts in its place, or under
// the name of a declaration or of a constant.
func TestCallbacksThatRunAtOnce(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "callbacks-that-run-at-once.txt")
}

// TestObjectsKnownInTwoWays verifies that a write through a weaker name reaches an object
// that the prover knows without a type in one place and with one in another: a literal,
// and the variable that an assignment gives it to.
func TestObjectsKnownInTwoWays(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-known-in-two-ways.txt")
}

// TestFunctionsUnderNoKnownName verifies that a function counts for every name when the
// name it is written under is not known.
func TestFunctionsUnderNoKnownName(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-under-no-known-name.txt")
}

// TestValuesGivenToATrap verifies that a trap of a Proxy gets the written value also when
// none of its parameters names it.
func TestValuesGivenToATrap(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "values-given-to-a-trap.txt")
}

// TestWrittenInOtherStatements verifies that what a loop, a switch or a try statement
// assigns is unknown behind it, also from the callback of forEach and also whether it is
// undefined.
func TestWrittenInOtherStatements(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "written-in-other-statements.txt")
}

// TestObjectsHeldByOthers verifies that a write through the name of an object without a
// type ends what is known of the objects it was put into.
func TestObjectsHeldByOthers(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-held-by-others.txt")
}

// TestFunctionsUnderUnknownKeys verifies that a function that is put into an object under
// an unknown name counts for that object, whatever type it gets later, and not for the
// lists and the objects of other types.
func TestFunctionsUnderUnknownKeys(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-under-unknown-keys.txt")
}

// TestObjectsUnderUnknownNames verifies that a write through a weaker type is reported
// where the object came in under a name whose value the prover does not know: a part of a
// parameter, a parameter that may be missing, or a variable of the function around.
func TestObjectsUnderUnknownNames(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-under-unknown-names.txt")
}

// TestObjectsAddedToWeakerLists verifies that an object which a method adds to a list or
// a collection of a weaker type is reported when it is changed there, also when code of
// the project can stand in the place of the library.
func TestObjectsAddedToWeakerLists(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-added-to-weaker-lists.txt")
}

// TestDefaultsInParameters verifies that a default and a computed key inside the pattern
// of a parameter are read as part of the function.
func TestDefaultsInParameters(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "defaults-in-parameters.txt")
}

// TestVariablesWithoutAType verifies that an object is reported when a function inside
// changes it through a variable whose type TypeScript found.
func TestVariablesWithoutAType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "variables-without-a-type.txt")
}

// TestCopiesGivenAway verifies that the parts of a copy are the same objects as those of
// what was copied.
func TestCopiesGivenAway(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "copies-given-away.txt")
}

// TestConstantsAndIndexSignatures verifies that neither "as const" nor an index signature
// hides that an object can be written.
func TestConstantsAndIndexSignatures(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "constants-and-index-signatures.txt")
}

// TestMethodsOfTexts verifies that a method of a text or a number ends no fact when it
// can change no object, and that a variable of a namespace may be given away.
func TestMethodsOfTexts(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "methods-of-texts.txt")
}

// TestOptionsWithGetters verifies that a function of the library which reads its options, a copy and
// a function of a package run the getters of what they get.
func TestOptionsWithGetters(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "options-with-getters.txt")
}

// TestFieldsOfThis verifies that a method proves a field of its object again when it gave
// what the field holds to a weaker type.
func TestFieldsOfThis(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-of-this.txt")
}

// TestIteratorsAndCallbacks verifies that what an iterator, a generator and the callback
// of a library function get are the objects that are stored, and that correct loops over
// them are accepted.
func TestIteratorsAndCallbacks(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "iterators-and-callbacks.txt")
}

// TestUnknownValuesHeld verifies that a value the prover does not know stays the same
// object when it is stored in a known one and read back.
func TestUnknownValuesHeld(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "unknown-values-held.txt")
}

// TestAssertedTypeParameters verifies that an assertion to a type parameter gives an object only
// the types that the calls of its function ask for, and that the question what stands in the place
// of JSON.parse has an end.
func TestAssertedTypeParameters(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "asserted-type-parameters.txt")
}

// TestAssertedTypeParameterChangesNoFunction verifies that a function which asserts its type parameter is
// reported alone: beside a table of functions, it puts none of them into the library.
func TestAssertedTypeParameterChangesNoFunction(test *testing.T) {
	test.Parallel()

	for name, cast := range map[string]string{
		"a parsed text": "function cast<Value>(value: unknown): Value { return value as Value; }\n" +
			"export function load(text: string): Item { return cast<Item>(JSON.parse(text)); }\n",
		"the type that the place asks for": "const cast = <Value,>(value: unknown): Value => value as Value;\n" +
			"export function load(text: unknown): Item { const shown: Item = cast(text); return shown; }\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectMessages(test, projectMessages(test, []moduleFile{{name: mainModule, text: libraryImport +
				chosenTypes + cast + `const handlers: Record<string, () => boolean> = {};
export function register(key: string, handler: () => boolean): void { handlers[key] = handler; }
export function priceOf(price: number): PositiveOrZeroNumber { return price >= 0 && price < 9 ? price : 0; }
`}}), "Contract not proven for return value of cast")
		})
	}
}
