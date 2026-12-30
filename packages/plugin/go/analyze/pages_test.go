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

// TestOwnElementsThatEnd verifies that the methods which the page runs for the elements of a program are
// followed, and that a class of elements which makes no element of its own class again is proven to end.
func TestOwnElementsThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "own-elements-that-end.txt")
}

// TestOwnElementsThatMayNotEnd verifies that an element whose methods make, move or change such an
// element again counts as a recursion.
func TestOwnElementsThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "own-elements-that-may-not-end.txt")
}
