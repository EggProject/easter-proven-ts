package analyze_test

import "testing"

// TestNumbersWhereAnEnumStands verifies that a plain number, which TypeScript takes for
// every numeric enum, is undecided wherever an enum is asked for, and that the members of
// an enum and what |, &, ^ and ~ make of them pass.
func TestNumbersWhereAnEnumStands(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "numbers-where-an-enum-stands.txt")
}
