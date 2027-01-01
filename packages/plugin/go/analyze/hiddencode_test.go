package analyze_test

import "testing"

// TestHiddenTraversals verifies that an iterator which a method of the library reads to its end is judged in
// whatever way the call names the method: through call, apply, bind, Reflect.apply, a constant or a pattern.
func TestHiddenTraversals(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "hidden-traversals.txt")
}

// TestCollectionsOfSeveralKinds verifies that forEach of a Set or a Map is judged whatever else its type says:
// it can be undefined, a list or a class of the project, or have further fields.
func TestCollectionsOfSeveralKinds(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "collections-of-several-kinds.txt")
}

// TestRegularExpressionMembers verifies that the end of a class that extends RegExp takes in what the library
// runs of it: flags reads eight fields, and split and matchAll make a new object of the class.
func TestRegularExpressionMembers(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "regular-expression-members.txt")
}

// TestReplacedOperations verifies that a proof takes no operation of the library for one that the program has
// put in its place: pop of a class or of a single list, and a method of every text.
func TestReplacedOperations(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "replaced-operations.txt")
}
