package analyze_test

import "testing"

// TestOptionalParametersAndFields verifies that a parameter and a field with a question mark have
// their type or are undefined, and nothing else.
func TestOptionalParametersAndFields(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "optional-parameters-and-fields.txt")
}
