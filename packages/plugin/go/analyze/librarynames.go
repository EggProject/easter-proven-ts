package analyze

// The names of the types and of the objects of the library of TypeScript that
// several rules read.
const (
	errorTypeName          = "Error"
	rangeErrorTypeName     = "RangeError"
	typeErrorTypeName      = "TypeError"
	uint8ArrayTypeName     = "Uint8Array"
	arrayConstructorName   = "ArrayConstructor"
	objectConstructorName  = "ObjectConstructor"
	promiseConstructorName = "PromiseConstructor"
	weakSetTypeName        = "WeakSet"
	stringConstructorName  = "StringConstructor"
	symbolConstructorName  = "SymbolConstructor"
	errorConstructorName   = "ErrorConstructor"
	asyncIteratorTypeName  = "AsyncIterator"
	iteratorClass          = "Iterator"

	asyncIterableName         = "AsyncIterable"
	iterableIteratorName      = "IterableIterator"
	asyncIterableIteratorName = "AsyncIterableIterator"
)

// The names of the methods of the library that several rules read.
const (
	differenceMethod          = "difference"
	everyMethod               = "every"
	getOrInsertComputedMethod = "getOrInsertComputed"
	getOrInsertMethod         = "getOrInsert"
	intersectionMethod        = "intersection"
	someMethod                = "some"
	symmetricDifferenceMethod = "symmetricDifference"
	takeMethod                = "take"
	toLocaleStringMember      = "toLocaleString"
	unionMethod               = "union"
	callMethod                = "call"
	allSettledMethod          = "allSettled"
	matchAllMethod            = "matchAll"
	hasMethod                 = "has"
	isSubsetOfMethod          = "isSubsetOf"
	isSupersetOfMethod        = "isSupersetOf"
	isDisjointFromMethod      = "isDisjointFrom"
)

// memberSeparator stands between the name of a type and the one of its member, and between the names
// in the name of a function, as in React.createElement.
const memberSeparator = "."
