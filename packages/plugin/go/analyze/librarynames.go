package analyze

// The names of the types and of the objects of the library of TypeScript that
// several rules read.
const (
	bigIntObject           = "BigInt"
	jsonObject             = "JSON"
	errorTypeName          = "Error"
	rangeErrorTypeName     = "RangeError"
	typeErrorTypeName      = "TypeError"
	uint8ArrayTypeName     = "Uint8Array"
	weakMapTypeName        = "WeakMap"
	arrayConstructorName   = "ArrayConstructor"
	objectConstructorName  = "ObjectConstructor"
	promiseConstructorName = "PromiseConstructor"
)

// The names of the methods of the library that several rules read.
const (
	addMethod                 = "add"
	concatMethod              = "concat"
	copyWithinMethod          = "copyWithin"
	differenceMethod          = "difference"
	entriesMethod             = "entries"
	everyMethod               = "every"
	flatMapMethod             = "flatMap"
	flatMethod                = "flat"
	findLastMethod            = "findLast"
	fromMethod                = "from"
	getOrInsertComputedMethod = "getOrInsertComputed"
	getOrInsertMethod         = "getOrInsert"
	groupByMethod             = "groupBy"
	intersectionMethod        = "intersection"
	keysMethod                = "keys"
	mapMethod                 = "map"
	reverseMethod             = "reverse"
	setMethod                 = "set"
	someMethod                = "some"
	symmetricDifferenceMethod = "symmetricDifference"
	takeMethod                = "take"
	toLocaleStringMember      = "toLocaleString"
	toReversedMethod          = "toReversed"
	toSplicedMethod           = "toSpliced"
	unionMethod               = "union"
	valuesMethod              = "values"
	withMethod                = "with"
)

// memberSeparator stands between the name of a type and the one of its member.
const memberSeparator = "."
