package analyze_test

import "testing"

// TestEmptyListsAndGenericResults verifies what stands beside something that names no type
// or no condition: [] and undefined say nothing of an element, a copy of a list drops the
// conditions of its numbers, and Box<number> is not Box<PositiveNumber>, although it is for
// TypeScript.
func TestEmptyListsAndGenericResults(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "empty-lists-and-generic-results.txt")
}
