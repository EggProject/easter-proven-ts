package analyze_test

import "testing"

// TestRecursionsThatEnd verifies that a recursion is proven to end when a text or a list gets
// shorter, or a value lower, whatever form the call has.
func TestRecursionsThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "recursions-that-end.txt")
}

// TestRecursionsThatMayNotEnd verifies that the twins of these recursions keep a message: the
// part is not shorter, another name makes it longer, or the program replaces what is called.
// Each one is a program of its own, because a replaced method counts for the whole program.
func TestRecursionsThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "recursions-that-may-not-end.txt")
}
