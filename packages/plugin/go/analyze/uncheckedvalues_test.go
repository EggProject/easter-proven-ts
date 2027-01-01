package analyze_test

import "testing"

// TestValuesThatNothingChecks verifies that a value of the type any, and one that can be undefined,
// proves nothing until a test shows its type.
func TestValuesThatNothingChecks(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "values-that-nothing-checks.txt")
}

// TestCallsOfAFunctionAsAValue verifies what a function gets and does that the library calls, that may
// be missing, or that a name hides.
func TestCallsOfAFunctionAsAValue(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "calls-of-a-function-as-a-value.txt")
}

// TestValuesThatTheCodeClaims verifies that a !, an assertion and a type argument prove nothing about a value,
// and that a part which is known to be there stays known.
func TestValuesThatTheCodeClaims(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "values-that-the-code-claims.txt")
}
