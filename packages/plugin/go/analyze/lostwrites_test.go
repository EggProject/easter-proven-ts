package analyze_test

import "testing"

// TestEveryWriteIsProvenAndEveryExpressionRuns verifies that a write in a place that is no
// statement of the function itself (a static block, a namespace, a nested function, extends,
// a field, a decorator, a condition of a loop, a pattern) has the obligations of the declared
// type, and that the calls there are proven, too.
func TestEveryWriteIsProvenAndEveryExpressionRuns(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "lost-writes.txt")
}

// TestWhatWasWrittenIsReadAgain verifies that a field, a length and an element have the value
// that was written, that the fact of a guard stays, and that a disproof shows only values that
// a run can have.
func TestWhatWasWrittenIsReadAgain(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-read-again.txt")
}

// TestWhatACollectionGetsHasItsType verifies that what is put into a Map, a Set or a WeakMap,
// and what a setter gets under a weaker type, has the condition that the type asks for.
func TestWhatACollectionGetsHasItsType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "stored-in-collections.txt")
}

// TestReadonlyPartKeepsItsValueWhileNobodyCanWriteIt verifies that a readonly field and array
// keep their value only where no other name of the object can change them.
func TestReadonlyPartKeepsItsValueWhileNobodyCanWriteIt(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "readonly-parts.txt")
}

// TestADisproofNeedsCodeThatRuns verifies that a disproof does not rely on what a getter can
// change of which nobody knows that it stands behind a field: neither on whether an object is
// there, nor on the length of a list, which still limits a loop.
func TestADisproofNeedsCodeThatRuns(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "fields-that-a-getter-can-give.txt")
}

// TestCapturedVariableGetsAValueOfItsType verifies the writes of a variable that a function
// captures, and that a value whose type fits is accepted.
func TestCapturedVariableGetsAValueOfItsType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "captured-variables.txt")
}

// TestVariableOfANamespaceIsAField verifies that a variable that a namespace exports can be
// written as a field of the namespace.
func TestVariableOfANamespaceIsAField(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "variables-of-a-namespace.txt")
}

// TestDeletedFieldIsUndefined verifies what is known of a field after delete, and after
// undefined was written into it.
func TestDeletedFieldIsUndefined(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "deleted-fields.txt")
}

// TestAWriteInEveryFormIsProven verifies that a write is proven in every form of the
// language that can hold an expression. TestEveryFormHoldsAWrite shows that none is missing.
func TestAWriteInEveryFormIsProven(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "writes-in-every-form.txt")
}

// TestObjectOfOneFunctionStaysTheSame verifies that an object that only variables of its own
// function name keeps its fields while other code runs, and that every way in which another
// function gets the object ends that.
func TestObjectOfOneFunctionStaysTheSame(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-of-one-function.txt")
}

// TestVariableFromOutsideHasItsDeclaredType verifies that a write to a variable that another
// function declares has the obligations of its type, that a function which reads the variable
// can rely on the type until other code runs, and that a weaker name ends that.
func TestVariableFromOutsideHasItsDeclaredType(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "variables-from-outside.txt")
}

// TestObjectInAFieldIsTheStoredOne verifies that a field gives back the object that was stored in
// it, with what was written into it since through any name, and that code which gets the object
// around it through a weaker type leaves nothing known inside.
func TestObjectInAFieldIsTheStoredOne(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-in-a-field.txt")
}

// TestObjectOfOneFunctionStaysTheSameInALoop verifies that such an object also keeps its fields
// while the function itself writes other objects, in a loop too, and that a copy of it has them.
func TestObjectOfOneFunctionStaysTheSameInALoop(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "objects-of-one-function-in-a-loop.txt")
}

// TestWritesBehindAQuestionMark verifies that what the rest of a chain writes behind ?. is
// written only when the value before it is there, wherever the write stands in the chain.
func TestWritesBehindAQuestionMark(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "writes-behind-a-question-mark.txt")
}

// TestTextsBehindAQuestionMark verifies that a method of a text behind ?. gives what it gives
// for a text that is there, and undefined for one that is not.
func TestTextsBehindAQuestionMark(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "texts-behind-a-question-mark.txt")
}

// TestListsAfterAConversionToText verifies that the code which a template runs, to convert a
// value or as its tag, changes a list only when it can get the list.
func TestListsAfterAConversionToText(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "lists-after-a-conversion-to-text.txt")
}
