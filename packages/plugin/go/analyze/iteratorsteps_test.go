package analyze_test

import "testing"

// TestCodeThatRunsWithoutACall verifies that a fact ends where a getter, an iterator, a
// conversion, instanceof or using runs code that breaks it, and stays where that code changes
// nothing.
func TestCodeThatRunsWithoutACall(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "code-that-runs-without-a-call.txt")
}

// TestStepsOfIterators verifies that what a generator got when it was called counts as changed
// at each step of its iterator, also when a loop closes it after a return gave its value.
func TestStepsOfIterators(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "steps-of-iterators.txt")
}

// TestInstancesAreTestedLikeACall verifies that instanceof gives its left side to
// Symbol.hasInstance like a call: the value fulfils the type of the parameter, and what the
// function writes through a weaker type is proven when the function around it returns.
func TestInstancesAreTestedLikeACall(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "tests-of-instances.txt")
}
