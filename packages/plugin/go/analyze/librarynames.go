package analyze

// The names of the types and of the objects of the library of TypeScript that
// several rules read.
const (
	bigIntObject           = "BigInt"
	errorTypeName          = "Error"
	rangeErrorTypeName     = "RangeError"
	typeErrorTypeName      = "TypeError"
	uint8ArrayTypeName     = "Uint8Array"
	arrayConstructorName   = "ArrayConstructor"
	objectConstructorName  = "ObjectConstructor"
	promiseConstructorName = "PromiseConstructor"
	functionTypeName       = "Function"
	weakSetTypeName        = "WeakSet"
	stringConstructorName  = "StringConstructor"
	symbolConstructorName  = "SymbolConstructor"
	errorConstructorName   = "ErrorConstructor"
	booleanTypeName        = "Boolean"
	asyncIteratorTypeName  = "AsyncIterator"
	iteratorClass          = "Iterator"
)

// The names of the methods of the library that several rules read.
const (
	copyWithinMethod          = "copyWithin"
	differenceMethod          = "difference"
	everyMethod               = "every"
	flatMapMethod             = "flatMap"
	flatMethod                = "flat"
	findLastMethod            = "findLast"
	getOrInsertComputedMethod = "getOrInsertComputed"
	getOrInsertMethod         = "getOrInsert"
	intersectionMethod        = "intersection"
	keysMethod                = "keys"
	someMethod                = "some"
	symmetricDifferenceMethod = "symmetricDifference"
	takeMethod                = "take"
	toLocaleStringMember      = "toLocaleString"
	toSplicedMethod           = "toSpliced"
	unionMethod               = "union"
	withMethod                = "with"
	isFiniteFunction          = "isFinite"
	isNaNFunction             = "isNaN"
	callMethod                = "call"
	getMethod                 = "get"
	allSettledMethod          = "allSettled"
	matchAllMethod            = "matchAll"
	hasMethod                 = "has"
	replaceMethod             = "replace"
	replaceAllMethod          = "replaceAll"
	isSubsetOfMethod          = "isSubsetOf"
	isSupersetOfMethod        = "isSupersetOf"
	isDisjointFromMethod      = "isDisjointFrom"
)

// memberSeparator stands between the name of a type and the one of its member.
const memberSeparator = "."
