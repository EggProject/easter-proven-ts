package analyze

import (
	"slices"
	"strings"
	"testing"
)

// Every function of the list names the clause that shows that it ends, and the
// functions that run the listeners of an event are not in it.
func TestEndingFunctionsNameTheirClauses(test *testing.T) {
	test.Parallel()

	functions := endingFunctions()
	for name, function := range functions {
		if !strings.HasPrefix(function.clause, "sec-") && !strings.HasPrefix(function.clause, "https://") {
			test.Errorf("%s has the clause %q", name, function.clause)
		}
	}

	for _, name := range []string{
		"EventTarget.dispatchEvent", "AbortController.abort", "EventEmitter.emit", "HTMLElement.click", "Reflect.apply",
	} {
		if _, listed := functions[name]; listed {
			test.Errorf("%s runs code of the project that no edge shows", name)
		}
	}
}

// Only a function that the list names as one that changes nothing counts as such: one that is not
// listed, and one whose behaviour is not stated, can change what it gets.
func TestOnlyListedFunctionsChangeNothing(test *testing.T) {
	test.Parallel()

	functions := endingFunctions()
	onlyReads := func(name string) bool { return functions[listedName(name)].leaves }

	for _, name := range []string{
		"Array.notYetInTheLibrary", "Array.push", "Array.sort", "Map.set", "Set.clear",
		"Object.assign", "Array.copyWithin",
	} {
		if onlyReads(name) {
			test.Errorf("%s counts as a function that changes nothing", name)
		}
	}

	for _, name := range []string{"Array.at", "Array.toSorted", "Map.get", "Math.max"} {
		if !onlyReads(name) {
			test.Errorf("%s counts as a function that can change something", name)
		}
	}

	if behaving(runsCallbacks).leaves {
		test.Error("a function counts as one that changes nothing, although nothing states it")
	}
}

// The proof that a traversal ends asks for the methods that change a list by their names. Each method of
// a list, a Set or a Map that the list of the functions that end does not call harmless is one of these
// names, and one that is not in that list has no proof that it ends.
func TestEveryChangeOfAListIsNamed(test *testing.T) {
	test.Parallel()

	named := slices.Concat(growingMethods(), shrinkingMethods(), movingMethods())

	for name, function := range endingFunctions() {
		owner, method, _ := strings.Cut(name, memberSeparator)
		if function.leaves || !slices.Contains(append(collections(), arrayTypeName), owner) || method == "new" {
			continue
		}

		if !slices.Contains(named, method) {
			test.Errorf("%s can change a list, and no rule of the traversals names it", name)
		}
	}
}
