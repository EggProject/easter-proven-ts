package analyze_test

import "testing"

// TestPagesThatEnd verifies that everyday code of a web page is proven to end: it makes elements,
// changes the tree, listens to events and raises some.
func TestPagesThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "pages-that-end.txt")
}

// TestPagesThatMayNotEnd verifies that a listener which a function of the page runs counts as code
// that this function calls: it can start the function again, or make a list longer that a loop reads.
func TestPagesThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "pages-that-may-not-end.txt")
}
