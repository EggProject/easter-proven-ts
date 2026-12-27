package analyze_test

import "testing"

// TestWalksThatEnd verifies that a walk along the parts of a value is proven to end when
// the program shows that no value that it gets has a cycle.
func TestWalksThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "walks-that-end.txt")
}

// TestWalksThatMayNotEnd verifies that a program that can close a cycle, or whose walk
// can go anywhere else than to a part, keeps its message. Each one is a program of its
// own, because one of them can change every value of a project.
func TestWalksThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "walks-that-may-not-end.txt")
}
