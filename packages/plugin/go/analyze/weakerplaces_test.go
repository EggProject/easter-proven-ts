package analyze_test

import "testing"

// TestTypesThatAValueShows verifies that the conditions of a type that no annotation at the
// place shows are found: behind typeof, in the type arguments of a function that is named
// before it is called, and in what a callback takes.
func TestTypesThatAValueShows(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "types-that-a-value-shows.txt")
}

// TestObjectsUnderAWeakerType verifies that an object that is changed through a name whose type
// asks for less than its own is reported, and that reading it there is not.
func TestObjectsUnderAWeakerType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-under-a-weaker-type.txt")
}
