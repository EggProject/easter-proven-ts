package analyze_test

import "testing"

// TestTypesReadFromTheirDeclarations verifies what the plugin reads out of a type that
// TypeScript shows without its condition: a field of a list, an overload, a then, two
// conditions of one number, and a type that names a part of itself.
func TestTypesReadFromTheirDeclarations(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-read-from-their-declarations.txt")
}
