package analyze_test

import "testing"

// TestReplacedOperations verifies that a proof takes no operation of the library for one that the program has
// put in its place: pop of a class or of a single list, and a method of every text.
func TestReplacedOperations(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "replaced-operations.txt")
}
