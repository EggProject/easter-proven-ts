package analyze_test

import "testing"

// TestLoopsThatEnd verifies that a loop or a recursion that ends for each input is proven to
// end, in the forms that everyday code has.
func TestLoopsThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "loops-that-end.txt")
}

// TestLoopsThatMayNotEnd verifies that the twins of these loops keep a message: each one differs
// in little, and runs without an end for some input.
func TestLoopsThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "loops-that-may-not-end.txt")
}
