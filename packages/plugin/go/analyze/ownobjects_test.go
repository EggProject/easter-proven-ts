package analyze_test

import "testing"

// TestLoopsWithObjectsOfOwnCode verifies that a loop that uses a Proxy, an object of a
// decorated class or a collection with an operation of the program keeps its message, on
// every way on which such an object comes into it. The loops beside such objects, which
// pass, are in the fixture termination-own-objects-elsewhere.
func TestLoopsWithObjectsOfOwnCode(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "loops-with-objects-of-own-code.txt")
}
