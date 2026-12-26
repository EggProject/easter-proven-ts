package analyze

// The names of the types and of the objects of the library of TypeScript that
// several rules read.
const (
	bigIntObject           = "BigInt"
	jsonObject             = "JSON"
	errorTypeName          = "Error"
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
	fromMethod                = "from"
	getOrInsertComputedMethod = "getOrInsertComputed"
	getOrInsertMethod         = "getOrInsert"
	groupByMethod             = "groupBy"
	keysMethod                = "keys"
	mapMethod                 = "map"
	reverseMethod             = "reverse"
	someMethod                = "some"
	takeMethod                = "take"
	toLocaleStringMember      = "toLocaleString"
	valuesMethod              = "values"
)

// memberSeparator stands between the name of a type and the one of its member.
const memberSeparator = "."
