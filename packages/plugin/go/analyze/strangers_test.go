package analyze_test

import "testing"

// TestFunctionValueBorrowsItsArguments verifies that a function which nobody can name
// only borrows what it gets, unless a function of the project writes it, or keeps it
// under a weaker type or for a later write.
func TestFunctionValueBorrowsItsArguments(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "borrowed-by-functions-without-a-name.txt")
}

// TestObjectsOfACopiedList verifies that the objects of a copied list are those of
// the list, for a function that stores them.
func TestObjectsOfACopiedList(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-of-a-copied-list.txt")
}

// TestResultHoldsAnArgument verifies that an object stays with the caller when only
// the result of the call holds it, and that the result can still change it.
func TestResultHoldsAnArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "results-that-hold-an-argument.txt")
}

// TestBodyBehindOverloads verifies that the types of the body count, and not only
// those of the overload that TypeScript chooses.
func TestBodyBehindOverloads(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "bodies-behind-overloads.txt")
}

// TestOneObjectInTwoPartsOfAnArgument verifies that a function does not get one object
// in two parts of an argument when it writes one of them under a weaker type.
func TestOneObjectInTwoPartsOfAnArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "one-object-in-two-parts-of-an-argument.txt")
}

// TestFunctionThatANamespaceGives verifies that a namespace can stand behind the type
// of an object with a method, with any function in the place of the method.
func TestFunctionThatANamespaceGives(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "functions-that-a-namespace-gives.txt")
}

// TestCallbackThatLoosensItsArgument verifies that an argument is given away when a
// function that can stand behind a callback reaches it, or a part of it, under a type
// that allows more than the parameter does.
func TestCallbackThatLoosensItsArgument(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "callbacks-that-loosen-an-argument.txt")
}
