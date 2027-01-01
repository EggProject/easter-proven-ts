package analyze_test

import "testing"

// The programs of these tests name a type, or make a value, in a way whose type the plugin
// once worked out unlike TypeScript does.

func TestTypesBehindAName(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-behind-a-name.txt")
}

func TestConditionalAndMappedTypes(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "conditional-and-mapped-types.txt")
}

func TestTypesOfExpressions(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-of-expressions.txt")
}

func TestNullInAUnion(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "null-in-a-union.txt")
}

// A type or a list that leads back to itself once overflowed the stack.
func TestTypesThatLeadBackToThemselves(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-lead-back-to-themselves.txt")
}

// A test shows that a value is there, in every form that TypeScript follows, and a comparison
// with an element of a list does not: the element can be missing itself.
func TestTestedOptionalValues(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "tested-optional-values.txt")
}
