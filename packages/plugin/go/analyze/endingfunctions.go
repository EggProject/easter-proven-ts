package analyze

import (
	"maps"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callbackWay is what a function of the library does with the functions that it
// gets.
type callbackWay int

const (
	// runsCallbacks calls them before it returns, or in the queue of microtasks,
	// which is emptied before a timer gets its turn.
	runsCallbacks callbackWay = iota
	// keepsCallbacks stores them like every other value and calls none.
	keepsCallbacks
	// defersCallbacks lets a timer or an event call them: other work gets its turn
	// before. An event is raised by functions that are not in the list.
	defersCallbacks
)

// endingFunction is a function of ECMAScript or of the platform that ends by its
// specification, apart from the code of the project that it runs, and from an
// iterable that it reads: whether that one ends is decided where iterables are.
type endingFunction struct {
	// clause is the clause of the specification that shows it: a clause of
	// ECMAScript (https://tc39.es/ecma262/), or a full address.
	clause string
	// calls are the names of the methods that it calls on what it gets.
	calls     string
	callbacks callbackWay
	// converts says that it converts or reads what it gets, so that toString,
	// valueOf, toJSON, an accessor or an iterator of the project runs.
	converts bool
	// overrides says that it calls other methods of the object, which a class of
	// the project can override.
	overrides bool
	// species says that it makes a new object with the constructor of the object.
	species bool
	// deep says that it reads the members of the members too.
	deep bool
	// held says that it also calls the functions that the object keeps.
	held bool
	// named says that the object it makes can have members of any name.
	named bool
	// reveals says that it gives what no edge shows, such as the prototype.
	reveals bool
	// simple says that a member of the object that it makes gives what the arguments
	// hold, and never this object again.
	simple bool
	// flattens says that it reads lists inside of lists as deep as its argument says.
	flattens bool
	// maps says that the list that it makes holds only what its callback gives.
	maps bool
	// indexed says that it reads a list by its length and its places, and runs no iterator.
	indexed bool
}

// endingGroup are functions of the same interfaces that behave alike. The clause
// of each one is the prefix and its name in small letters.
type endingGroup struct {
	owners, prefix, names string
	behaviour             endingFunction
}

// members are the functions of a group, each with its clause, by the name that
// libraryName gives.
func (group *endingGroup) members() map[string]endingFunction {
	functions := map[string]endingFunction{}

	for _, owner := range wordsOf(group.owners) {
		for _, name := range wordsOf(group.names) {
			function := group.behaviour
			function.clause = group.prefix + strings.ToLower(name)
			functions[owner+memberSeparator+name] = function
		}
	}

	return functions
}

// wordsOf are the names in a list that spaces separate.
func wordsOf(list string) []string {
	return strings.Fields(list)
}

// The ways in which the functions of the list behave.
func (function endingFunction) converting() endingFunction {
	function.converts = true

	return function
}

func (function endingFunction) runningOwn() endingFunction {
	function.converts, function.overrides = true, true

	return function
}

func (function endingFunction) makingSame() endingFunction {
	function.species = true

	return function
}

func (function endingFunction) readingTrees() endingFunction {
	function.deep = true

	return function
}

func (function endingFunction) runningHeld() endingFunction {
	function.held = true

	return function
}

func (function endingFunction) naming() endingFunction {
	function.named = true

	return function
}

func (function endingFunction) revealing() endingFunction {
	function.converts, function.reveals = true, true

	return function
}

func (function endingFunction) makingSimple() endingFunction {
	function.simple = true

	return function
}

func (function endingFunction) calling(names string) endingFunction {
	function.calls = names

	return function
}

func (function endingFunction) flattening() endingFunction {
	function.flattens = true

	return function
}

func (function endingFunction) mapping() endingFunction {
	function.maps = true

	return function
}

func (function endingFunction) indexing() endingFunction {
	function.indexed = true

	return function
}

func (function endingFunction) overriding() endingFunction {
	function.overrides = true

	return function
}

func behaving(way callbackWay) endingFunction {
	return endingFunction{
		clause: "", callbacks: way, converts: false, overrides: false, species: false, deep: false, held: false,
		named: false, reveals: false, simple: false, calls: "", flattens: false, maps: false,
		indexed: false,
	}
}

// endingFunctions are the functions that end, by the name that libraryName gives.
// A function that is missing is undecided. dispatchEvent, abort, emit and click
// are missing on purpose: they run the listeners before they return.
func endingFunctions() map[string]endingFunction {
	functions := map[string]endingFunction{}

	for _, group := range slices.Concat(
		listFunctions(), collectionFunctions(), bufferFunctions(), textFunctions(), languageFunctions(),
		objectFunctions(), promiseFunctions(), webFunctions(),
	) {
		maps.Copy(functions, group.members())
	}

	for _, group := range slices.Concat(
		constructingFunctions(), symbolFunctions(), plainFunctions(), platformFunctions(), webConstructors(),
	) {
		function := group.behaviour
		function.clause = group.prefix

		for _, name := range wordsOf(group.names) {
			functions[name] = function
		}
	}

	return functions
}

// The clauses of the functions of the objects Array and Object.
const (
	arrayClauses  = "sec-array."
	objectClauses = "sec-object."
)

func listFunctions() []endingGroup {
	const lists, array = "Array ReadonlyArray", "sec-array.prototype."

	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{lists, array, "at entries every find findIndex findLast findLastIndex forEach includes indexOf keys " +
			"lastIndexOf reduce reduceRight some toReversed values", runs},
		{lists, array, "toSorted", runs.converting()},
		{arrayTypeName, array, sortMethod, runs.converting()},
		{arrayTypeName, array, "copyWithin fill pop push reverse shift unshift", keeps},
		{arrayTypeName, array, spliceMethod, keeps.makingSame()},
		{lists, array, "concat toSpliced with", keeps.makingSame()},
		{lists, array, "filter slice", runs.makingSame()},
		{lists, array, "flatMap map", runs.makingSame().mapping()},
		{lists, array, flatMethod, runs.makingSame().flattening()},
		{lists, array, "join toString", runs.runningOwn()},
		{lists, array, toLocaleStringMember, runs.runningOwn().readingTrees().calling(toLocaleStringMember)},
		{arrayConstructorName, arrayClauses, fromMethod, runs.converting()},
		{arrayConstructorName, arrayClauses, "fromAsync", runs.converting().calling(thenMethod)},
		{
			iteratorTypeName,
			"sec-iterator.prototype.",
			"drop every filter find flatMap forEach map reduce some take toArray",
			runs.overriding().calling("next return"),
		},
		{arrayConstructorName, arrayClauses, "isArray of", keeps},
		{iteratorConstructor, "sec-iterator.", "concat from zip zipKeyed", runs.converting()},
		{"Generator", "sec-generator.prototype.", iteratorSteps, keeps},
		{"AsyncGenerator", "sec-asyncgenerator-prototype-", iteratorSteps, keeps},
	}
}

// collectionFunctions are the functions of the collections with keys, and of what
// keeps functions or objects.
func collectionFunctions() []endingGroup {
	const keyed, unkeyed, weak = "sec-map.prototype.", "sec-set.prototype.", "sec-weakmap.prototype."

	runs, keeps, defers := behaving(runsCallbacks), behaving(keepsCallbacks), behaving(defersCallbacks)

	return []endingGroup{
		{mapTypeName, keyed, "clear delete entries get has keys set values", keeps},
		{readonlyMapTypeName, keyed, "entries get has keys values", keeps},
		{"Map ReadonlyMap", keyed, "forEach", runs},
		{weakMapTypeName, weak, "delete get has set", keeps},
		{setTypeName, unkeyed, "add clear delete entries has keys values", keeps},
		{readonlySetTypeName, unkeyed, "entries has keys values", keeps},
		{everySet, unkeyed, "forEach", runs},
		{everySet, unkeyed, "difference intersection isDisjointFrom isSubsetOf isSupersetOf " +
			"symmetricDifference union", keeps.runningOwn().calling("has keys next")},
		{weakSetTypeName, "sec-weakset.prototype.", "add delete has", keeps},
		{"WeakRef", "sec-weak-ref.prototype.", "deref", keeps},
		{disposableStack, "sec-disposablestack.prototype.", "adopt defer move use", keeps},
		{disposableStack, "sec-disposablestack.prototype.", "dispose", keeps.runningHeld()},
		{asyncDisposableStack, "sec-asyncdisposablestack.prototype.", "adopt defer move use", keeps},
		{asyncDisposableStack, "sec-asyncdisposablestack.prototype.", "disposeAsync", keeps.runningHeld()},
		{mapTypeName, keyed, getOrInsertMethod, keeps},
		{mapTypeName, keyed, getOrInsertComputedMethod, runs},
		{weakMapTypeName, weak, getOrInsertMethod, keeps},
		{weakMapTypeName, weak, getOrInsertComputedMethod, runs},
		{"FinalizationRegistry", "sec-finalization-registry.prototype.", "register unregister", defers},
	}
}

// everySet are the interfaces of a Set.
const everySet = setTypeName + nameSeparator + readonlySetTypeName

// typedArrayNames are the interfaces of the lists of numbers in a buffer.
func typedArrayNames() string { return strings.Join(typedArrays(), nameSeparator) }

// bufferFunctions are the functions of buffers and of the lists over them.
// Atomics.wait is missing on purpose: it waits until another thread wakes it.
func bufferFunctions() []endingGroup {
	const clause = "sec-%typedarray%.prototype."

	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{
			typedArrayNames(),
			clause,
			"at copyWithin entries every fill find findIndex findLast findLastIndex forEach includes " +
				"indexOf keys lastIndexOf reduce reduceRight reverse set some sort toReversed toSorted values with",
			converting,
		},
		{typedArrayNames(), clause, "filter map slice subarray", converting.makingSame()},
		{typedArrayNames(), clause, "join toLocaleString toString", converting.runningOwn()},
		{named(typedArrayNames(), "Constructor"), "sec-%typedarray%.", "from of", converting},
		{uint8ArrayTypeName, "sec-uint8array.prototype.", "setFromBase64 setFromHex toBase64 toHex", converting},
		{"Uint8ArrayConstructor", "sec-uint8array.", "fromBase64 fromHex", converting},
		{
			"ArrayBuffer", "sec-arraybuffer.prototype.", "resize slice transfer transferToFixedLength",
			converting.makingSame(),
		},
		{"ArrayBufferConstructor", "sec-arraybuffer.", "isView", converting},
		{"SharedArrayBuffer", "sec-sharedarraybuffer.prototype.", "grow slice", converting.makingSame()},
		{"DataView", "sec-dataview.prototype.", "getBigInt64 getBigUint64 getFloat16 getFloat32 getFloat64 getInt16 " +
			"getInt32 getInt8 getUint16 getUint32 getUint8 setBigInt64 setBigUint64 setFloat16 setFloat32 setFloat64 " +
			"setInt16 setInt32 setInt8 setUint16 setUint32 setUint8", converting},
		{"Atomics", "sec-atomics.", "add and compareExchange exchange isLockFree load notify or pause store sub " +
			"waitAsync xor", converting},
	}
}

// nameSeparator stands between the names of a list.
const nameSeparator = " "

// named adds the same text to every name of a list.
func named(names, added string) string {
	return strings.ReplaceAll(names, nameSeparator, added+nameSeparator) + added
}

// matching are the members of a regular expression that a function of the library calls:
// RegExpExec calls exec, which the program can give the object itself, and the methods of a
// text call the ones with a well-known symbol
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexpexec).
func matching() string {
	return strings.Join([]string{
		execMethod, symbolMember(matchMethod), symbolMember(matchAllMethod), symbolMember(replaceMethod),
		symbolMember(searchMethod), symbolMember(splitMethod),
	}, nameSeparator)
}

func textFunctions() []endingGroup {
	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{stringObject, "sec-string.prototype.", "at charAt charCodeAt codePointAt concat endsWith includes indexOf " +
			"isWellFormed lastIndexOf localeCompare normalize padEnd padStart repeat " +
			"slice startsWith substr substring toLocaleLowerCase toLocaleUpperCase " +
			"toLowerCase toString toUpperCase toWellFormed trim trimEnd trimStart valueOf", converting.runningOwn()},
		{
			stringObject,
			"sec-string.prototype.",
			"match matchAll replace replaceAll search split",
			converting.runningOwn().calling(matching()),
		},
		{stringConstructorName, "sec-string.", "fromCharCode fromCodePoint raw", converting},
		{"NumberConstructor", "sec-number.", "isFinite isInteger isNaN isSafeInteger parseFloat parseInt", converting},
		{
			"Number",
			"sec-number.prototype.",
			"toExponential toFixed toLocaleString toPrecision toString valueOf",
			converting,
		},
		{
			"Math",
			"sec-math.",
			"abs acos acosh asin asinh atan atan2 atanh cbrt ceil clz32 cos cosh exp expm1 floor fround " +
				"hypot imul log log10 log1p log2 max min pow random round sign sin sinh sqrt tan tanh trunc",
			converting,
		},
		{bigIntObject, "sec-bigint.prototype.", "toLocaleString toString valueOf", converting},
		{"BigIntConstructor", "sec-bigint.", "asIntN asUintN", converting},
		{symbolConstructorName, "sec-symbol.", "for keyFor", converting},
		{symbolTypeName, "sec-symbol.prototype.", "toString valueOf", converting},
		{
			regularExpressionName,
			"sec-regexp.prototype.",
			"exec test toString",
			converting.runningOwn().calling(matching()),
		},
		{"DateConstructor", "sec-date.", "now parse UTC", converting},
		{dateObject, "sec-date.prototype.", "getDate getDay getFullYear getHours getMilliseconds getMinutes getMonth " +
			"getSeconds getTime getTimezoneOffset getUTCDate getUTCDay getUTCFullYear getUTCHours getUTCMilliseconds " +
			"getUTCMinutes getUTCMonth getUTCSeconds setDate setFullYear setHours setMilliseconds setMinutes " +
			"setMonth setSeconds setTime setUTCDate setUTCFullYear setUTCHours setUTCMilliseconds " +
			"setUTCMinutes setUTCMonth setUTCSeconds toDateString toISOString toJSON " +
			"toLocaleDateString toLocaleString toLocaleTimeString toString toTimeString toUTCString " +
			"valueOf", converting.runningOwn()},
	}
}

// languageFunctions are the functions of ECMA-402, the internationalization of
// ECMAScript, and of Temporal.
func languageFunctions() []endingGroup {
	const (
		clause     = settings.InternationalizationAddress + "#sec-intl."
		formatting = "format formatToParts resolvedOptions"
	)

	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{"Intl", clause, "getCanonicalLocales supportedValuesOf", converting},
		{
			"NumberFormat", clause + "numberformat.prototype.",
			"format formatRange formatRangeToParts formatToParts resolvedOptions", converting,
		},
		{
			"DateTimeFormat", clause + "datetimeformat.prototype.",
			"format formatRange formatRangeToParts formatToParts resolvedOptions", converting,
		},
		{"DurationFormat", clause + "durationformat.prototype.", formatting, converting},
		{
			"RelativeTimeFormat", clause + "relativetimeformat.prototype.", formatting,
			converting,
		},
		{"ListFormat", clause + "listformat.prototype.", formatting, converting},
		{"Collator", clause + "collator.prototype.", "compare resolvedOptions", converting},
		{"PluralRules", clause + "pluralrules.prototype.", "resolvedOptions select selectRange", converting},
		{"DisplayNames", clause + "displaynames.prototype.", "of resolvedOptions", converting},
		{"Segmenter", clause + "segmenter.prototype.", "resolvedOptions segment", converting},
		{"Locale", clause + "locale.prototype.", "maximize minimize toString", converting},
		{
			"Now", settings.TemporalAddress + "#sec-temporal.now.",
			"instant plainDateISO plainDateTimeISO plainTimeISO timeZoneId zonedDateTimeISO", converting,
		},
	}
}

func objectFunctions() []endingGroup {
	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{
			objectConstructorName, objectClauses, "getOwnPropertyDescriptor getOwnPropertyDescriptors getPrototypeOf",
			keeps.revealing(),
		},
		{reflectObject, "sec-reflect.", "get getOwnPropertyDescriptor getPrototypeOf", keeps.revealing()},
		{reflectObject, "sec-reflect.", "has isExtensible ownKeys preventExtensions", keeps.converting()},
		{errorConstructorName, "sec-error.", "isError", keeps},
		{jsonObject, "sec-json.", "isRawJSON rawJSON", runs.converting()},
		{objectConstructorName, objectClauses, "assign entries getOwnPropertyNames getOwnPropertySymbols " +
			"hasOwn is isExtensible isFrozen isSealed keys values", keeps.converting()},
		{objectConstructorName, objectClauses, "fromEntries", keeps.converting().naming()},
		{objectConstructorName, objectClauses, "freeze preventExtensions seal", keeps},
		{objectConstructorName, objectClauses, groupByMethod, runs.converting().naming()},
		{"MapConstructor", "sec-map.", groupByMethod, runs.converting()},
		{
			objectTypeName,
			"sec-object.prototype.",
			"hasOwnProperty isPrototypeOf propertyIsEnumerable toLocaleString toString " +
				valueOfMember,
			runs.runningOwn(),
		},
		{booleanTypeName, "sec-boolean.prototype.", valueOfMember, runs},
		{functionTypeName, "sec-function.prototype.", toStringMember, runs},
		{jsonObject, "sec-json.", "parse stringify", runs.converting().readingTrees().indexing()},
		{errorTypeName, "sec-error.prototype.", toStringMember, runs.runningOwn()},
	}
}

func promiseFunctions() []endingGroup {
	running := behaving(runsCallbacks).runningOwn().calling(thenMethod)

	return []endingGroup{
		{promiseConstructorName, "sec-promise.", "all allSettled any race", running.makingSame()},
		{promiseConstructorName, "sec-promise.", "reject resolve try", running.makingSame()},
		{"Promise", "sec-promise.prototype.", "catch finally then", running.makingSame()},
		{"PromiseLike", "sec-promise.prototype.", thenMethod, running.makingSame()},
		{
			promiseConstructorName, settings.AwaitDictionaryAddress + "#sec-promise.", "allKeyed allSettledKeyed",
			running.makingSame(),
		},
	}
}

// constructingFunctions are the constructors, also called without new. The prefix
// is the whole clause.
func constructingFunctions() []endingGroup {
	const constructors = settings.InternationalizationAddress + "#constructor-properties-of-the-intl-object"

	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{"", "sec-string-constructor-string-value", "StringConstructor.call StringConstructor.new", runs.runningOwn()},
		{"", "sec-number-constructor-number-value", "NumberConstructor.call NumberConstructor.new", runs.runningOwn()},
		{"", "sec-boolean-constructor-boolean-value", "BooleanConstructor.call BooleanConstructor.new", keeps},
		{"", "sec-bigint-constructor-number-value", "BigIntConstructor.call", runs.runningOwn()},
		{"", "sec-symbol-description", "SymbolConstructor.call", runs.converting()},
		{"", "sec-array", "ArrayConstructor.call ArrayConstructor.new", keeps},
		{"", "sec-object-value", "ObjectConstructor.call ObjectConstructor.new", keeps},
		{"", "sec-map-iterable", "MapConstructor.new", keeps.runningOwn()},
		{"", "sec-weakmap-iterable", "WeakMapConstructor.new", keeps.runningOwn()},
		{"", "sec-set-iterable", "SetConstructor.new", keeps.runningOwn()},
		{"", "sec-weakset-iterable", "WeakSetConstructor.new", keeps.runningOwn()},
		{"", "sec-promise-executor", "PromiseConstructor.new", runs.calling(thenMethod)},
		{"", "sec-promise.withResolvers", "PromiseConstructor.withResolvers", runs},
		{"", "sec-promise-resolve-functions", "PromiseWithResolvers.resolve", runs.converting().calling(thenMethod)},
		{"", "sec-promise-reject-functions", "PromiseWithResolvers.reject", runs},
		{"", "sec-weak-ref-target", "WeakRefConstructor.new", keeps},
		{"", "sec-disposablestack", "DisposableStackConstructor.new", keeps},
		{"", "sec-asyncdisposablestack", "AsyncDisposableStackConstructor.new", keeps},
		{
			"", "sec-finalization-registry-cleanup-callback", "FinalizationRegistryConstructor.new",
			behaving(defersCallbacks),
		},
		{
			"",
			"sec-suppressederror",
			"SuppressedErrorConstructor.call SuppressedErrorConstructor.new",
			keeps.converting(),
		},
		{"", "sec-typedarray-constructors", named(typedArrayNames(), "Constructor.new"), runs.converting()},
		{"", "sec-arraybuffer-length", "ArrayBufferConstructor.new", runs.converting()},
		{"", "sec-sharedarraybuffer-length", "SharedArrayBufferConstructor.new", runs.converting()},
		{"", "sec-dataview-buffer-byteoffset-bytelength", "DataViewConstructor.new", runs.converting()},
		{"", constructors, named(
			"Collator DateTimeFormat DisplayNames DurationFormat ListFormat Locale NumberFormat PluralRules "+
				"RelativeTimeFormat Segmenter", "Constructor.new",
		), runs.converting()},
		{
			"", constructors,
			"DateTimeFormatConstructor.call NumberFormatConstructor.call", runs.converting(),
		},
		{"", "sec-date", "DateConstructor.call DateConstructor.new", runs.runningOwn()},
		{"", "sec-regexp-pattern-flags", "RegExpConstructor.call RegExpConstructor.new", runs.runningOwn()},
		{"", "sec-error-message", "ErrorConstructor.call ErrorConstructor.new", runs.converting().makingSimple()},
		{"", "sec-aggregate-error", "AggregateErrorConstructor.call AggregateErrorConstructor.new", keeps.converting()},
		{"", "sec-nativeerror", "EvalErrorConstructor.call EvalErrorConstructor.new RangeErrorConstructor.call " +
			"RangeErrorConstructor.new ReferenceErrorConstructor.call ReferenceErrorConstructor.new " +
			"SyntaxErrorConstructor.call SyntaxErrorConstructor.new TypeErrorConstructor.call " +
			"TypeErrorConstructor.new " +
			"URIErrorConstructor.call URIErrorConstructor.new", runs.converting().makingSimple()},
	}
}

// symbolFunctions are the functions whose name is a symbol of ECMAScript.
func symbolFunctions() []endingGroup {
	const iterators = "ArrayIterator AsyncIteratorObject BuiltinIterator Generator IteratorObject MapIterator " +
		"RegExpStringIterator SetIterator StringIterator"

	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	matches := runs.runningOwn().calling(matching())

	return []endingGroup{
		{"", "sec-array.prototype-%symbol.iterator%", named("Array ReadonlyArray", iteratorSuffix), keeps},
		{"", "sec-%typedarray%.prototype-%symbol.iterator%", named(typedArrayNames(), iteratorSuffix), keeps},
		{"", "sec-string.prototype-%symbol.iterator%", named(stringObject, iteratorSuffix), keeps},
		{"", "sec-map.prototype-%symbol.iterator%", named("Map ReadonlyMap", iteratorSuffix), keeps},
		{"", "sec-set.prototype-%symbol.iterator%", named(everySet, iteratorSuffix), keeps},
		{"", "sec-%iteratorprototype%-%symbol.iterator%", named(iterators, iteratorSuffix), keeps},
		{"", "sec-regexp.prototype-%symbol.match%", "RegExp.[Symbol.match]", matches},
		{"", "sec-regexp-prototype-%symbol.matchall%", "RegExp.[Symbol.matchAll]", matches},
		{"", "sec-regexp.prototype-%symbol.replace%", "RegExp.[Symbol.replace]", matches},
		{"", "sec-regexp.prototype-%symbol.search%", "RegExp.[Symbol.search]", matches},
		{"", "sec-regexp.prototype-%symbol.split%", "RegExp.[Symbol.split]", matches},
		{"", "sec-symbol.prototype-%symbol.toprimitive%", "Symbol.[Symbol.toPrimitive]", keeps},
		{"", "sec-date.prototype-%symbol.toprimitive%", "Date.[Symbol.toPrimitive]", runs.runningOwn()},
		{"", "sec-function.prototype-%symbol.hasinstance%", "Function.[Symbol.hasInstance]", keeps.converting()},
		{"", "sec-disposablestack.prototype-%symbol.dispose%", "DisposableStack.[Symbol.dispose]", keeps.runningHeld()},
		{
			"",
			"sec-asyncdisposablestack.prototype-%symbol.asyncdispose%",
			"AsyncDisposableStack.[Symbol.asyncDispose]",
			keeps.runningHeld(),
		},
	}
}

// iteratorSuffix is the name of the method that gives the iterator of a value.
const iteratorSuffix = ".[Symbol.iterator]"

// plainFunctions are the functions of the global object of ECMAScript.
func plainFunctions() []endingGroup {
	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{"", "sec-parsefloat-string", "parseFloat", converting},
		{"", "sec-parseint-string-radix", "parseInt", converting},
		{"", "sec-isnan-number", isNaNFunction, converting},
		{"", "sec-isfinite-number", isFiniteFunction, converting},
		{"", "sec-encodeuri-uri", "encodeURI", converting},
		{"", "sec-encodeuricomponent-uricomponent", "encodeURIComponent", converting},
		{"", "sec-decodeuri-encodeduri", "decodeURI", converting},
		{"", "sec-decodeuricomponent-encodeduricomponent", "decodeURIComponent", converting},
	}
}

// protocols are the interfaces that the library only describes: what implements
// them is code of the project, which the graph finds by the value, or a value from
// outside.
func protocols() map[string]bool {
	return map[string]bool{
		iteratorClass:           true,
		asyncIteratorTypeName:   true,
		"Iterable":              true,
		"AsyncIterable":         true,
		"IterableIterator":      true,
		"AsyncIterableIterator": true,
		"Disposable":            true,
		"AsyncDisposable":       true,
	}
}

// platformFunctions are functions of browsers and of Node.js, recognised by their
// declaration in the library of TypeScript or in the types of Node.js. A timer
// lets other work get its turn before it calls the function that it got, and a
// listener runs when something raises its event; the queues of queueMicrotask and
// process.nextTick let nothing else in.
//
// Missing on purpose, because they run code of the project before they return:
// dispatchEvent, abort, click and emit; on, once and off of an EventEmitter, which
// raise newListener and removeListener; createElement, setAttribute, append and
// everything else that runs the reactions of a custom element.
func platformFunctions() []endingGroup {
	const (
		timers = settings.WebPagesAddress + "timers-and-user-prompts.html"
		frames = settings.WebPagesAddress + "imagebitmap-and-animations.html"
		node   = settings.NodeDocumentationAddress
		events = settings.DocumentAddress
	)

	runs, keeps, defers := behaving(runsCallbacks), behaving(keepsCallbacks), behaving(defersCallbacks)

	return []endingGroup{
		{"", timers + "#dom-settimeout", "setTimeout", defers},
		{"", timers + "#dom-setinterval", "setInterval", defers},
		{"", timers + "#dom-cleartimeout", "clearTimeout", keeps},
		{"", timers + "#dom-clearinterval", "clearInterval", keeps},
		{"", timers + "#dom-queuemicrotask", "queueMicrotask", runs},
		{"", frames + "#dom-animationframeprovider-requestanimationframe", "requestAnimationFrame " +
			"AnimationFrameProvider.requestAnimationFrame", defers},
		{"", frames + "#dom-animationframeprovider-cancelanimationframe", "cancelAnimationFrame " +
			"AnimationFrameProvider.cancelAnimationFrame", keeps},
		{"", node + "timers.html#setimmediatecallback-args", "setImmediate", defers},
		{"", node + "timers.html#clearimmediateimmediate", "clearImmediate", keeps},
		{"", node + "process.html#processnexttickcallback-args", "Process.nextTick", runs},
		{"", events + "#dom-eventtarget-addeventlistener", listenerPrefix + "addEventListener", defers.converting()},
		{
			"",
			events + "#dom-eventtarget-removeeventlistener",
			listenerPrefix + "removeEventListener",
			keeps.converting(),
		},
		{"", events + "#dom-eventtarget-eventtarget", "EventTarget.new", keeps},
		{"", events + "#dom-event-event", "Event.new", keeps.converting()},
	}
}

// listenerPrefix is the interface that every object with listeners inherits from.
const listenerPrefix = "EventTarget."

// listedName is the name under which a function of the library stands in the list.
// The library of TypeScript declares addEventListener again for each interface.
func listedName(name string) string {
	method := name[strings.LastIndex(name, memberSeparator)+singleMember:]
	if method == "addEventListener" || method == "removeEventListener" {
		return listenerPrefix + method
	}

	return name
}

// webFunctions are functions of browsers that Node.js mostly has too.
func webFunctions() []endingGroup {
	const (
		document = settings.DocumentAddress + "#dom-"
		address  = settings.UniformResourceLocatorAddress + "#dom-"
		fetching = settings.FetchAddress + "#"
	)

	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{"Console", settings.ConsoleAddress + "#", "assert clear count countReset debug dir dirxml error group " +
			"groupCollapsed groupEnd info log table time timeEnd timeLog trace warn", runs.runningOwn().readingTrees()},
		{"ParentNode", document + "parentnode-", "querySelector querySelectorAll", keeps.converting()},
		{"Document NonElementParentNode", document + "nonelementparentnode-", "getElementById", keeps.converting()},
		{
			searchParametersName, address + "urlsearchparams-", "append delete get getAll has set size sort",
			keeps.converting(),
		},
		{"Body", fetching + "dom-body-", "arrayBuffer blob formData json text", keeps},
		{"Performance", settings.HighResolutionTimeAddress + "#dom-performance-", "now", keeps},
	}
}

// webConstructors are the constructors and the plain functions of webFunctions.
// The prefix is the whole address.
func webConstructors() []endingGroup {
	const (
		address  = settings.UniformResourceLocatorAddress + "#"
		fetching = settings.FetchAddress + "#"
	)

	keeps := behaving(keepsCallbacks)

	return []endingGroup{
		{"", address + "dom-url-url", "URL.new", keeps.converting()},
		{"", address + "dom-urlsearchparams-urlsearchparams", "URLSearchParams.new", keeps.runningOwn()},
		{"", fetching + "dom-response", "Response.new", keeps.runningOwn()},
		{"", fetching + "dom-response-json", "Response.json", keeps.runningOwn().readingTrees()},
		{"", fetching + "dom-global-fetch", "fetch", keeps.runningOwn()},
		{
			"", settings.WebPagesAddress + "structured-data.html#dom-structuredclone", "structuredClone",
			keeps.converting().readingTrees(),
		},
	}
}
