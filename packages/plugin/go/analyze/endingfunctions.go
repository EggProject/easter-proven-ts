package analyze

import (
	"maps"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callbackWay is what a function of the library does with the functions that it
// gets.
type callbackWay uint8

const (
	// runsCallbacks calls them before it returns, or in the queue of microtasks,
	// which is emptied before a timer gets its turn.
	runsCallbacks callbackWay = iota
	// keepsCallbacks stores them like every other value in its object and calls none.
	keepsCallbacks
	// givesCallbacks calls none, and only what the function gives can hold them.
	givesCallbacks
	// readsCallbacks calls none and lets nothing hold them: it compares, converts or prints
	// what it gets.
	readsCallbacks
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
	// events are the names of the events of a page that it raises, for raisesNamed.
	events string
	// calls are the names of the methods that it calls on what it gets.
	calls string
	// callbacks is what it does with the functions that it gets.
	callbacks callbackWay
	// leaves says that it changes no list, no Set, no Map, no buffer and no field that was there before, and
	// belongs to no iterator that was made elsewhere: the edges show the code of an iterator that it reads. A
	// function that does not say so can change each of them.
	leaves bool
	// converts says that it converts or reads what it gets, so that toString,
	// valueOf, toJSON, an accessor or an iterator of the project runs.
	converts bool
	// texts says that it converts its arguments to texts, and reads no member and no element of
	// them: append of an element does so with everything that is no node.
	texts bool
	// apart says that it reads and gives its arguments only, and never what the object of the call
	// holds: createElement makes the same element whatever stands in the document.
	apart bool
	// empty says that it gives a new object that holds nothing yet, and nothing else: what the program
	// puts into the element later is no result of createElement
	// (https://dom.spec.whatwg.org/#concept-create-element).
	empty bool
	// overrides says that it calls other methods of the object, which a class of
	// the project can override.
	overrides bool
	// species says that it makes a new object with the constructor of the object.
	species bool
	// constructs says that it makes a new object with the constructor of an argument.
	constructs bool
	// deep says that it reads the members of the members too.
	deep bool
	// held says that it also calls the functions that the object keeps.
	held bool
	// later says that a function which it gets runs after its return: at an event, or when the object
	// that keeps it is disposed of.
	later bool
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
	// copies says that what it makes holds what it reads out of its first argument, and never
	// this argument.
	copies bool
	// defines says that it writes the members or the prototype of an object by their names.
	defines bool
	// plainFrom is the position from which on an argument leaves a call undecided (isPlainCall).
	plainFrom uint8
	// raises are the events of a page whose listeners it runs before it returns.
	raises raisedEvents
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

	for _, owner := range listedNames(group.owners) {
		for _, name := range listedNames(group.names) {
			function := group.behaviour
			function.clause = group.prefix + anchorOf(group.prefix, name)
			functions[owner+memberSeparator+name] = function
		}
	}

	return functions
}

// anchorOf is the end of the address of a function. The standards write it in small letters, and only the
// one of the files keeps the letters of the name (https://w3c.github.io/FileAPI/#dfn-readAsText).
func anchorOf(prefix, name string) string {
	if strings.HasPrefix(prefix, settings.FileAddress) {
		return name
	}

	return strings.ToLower(name)
}

// listedNames are the names in a list that spaces separate.
func listedNames(list string) []string {
	return strings.Fields(list)
}

// The ways in which the functions of the list behave.
func (function endingFunction) converting() endingFunction {
	function.converts = true

	return function
}

func (function endingFunction) convertingTexts() endingFunction {
	function.texts, function.apart = true, true

	return function
}

// finding is convertingTexts for a function that gives what the object of the call holds.
func (function endingFunction) finding() endingFunction {
	function.texts = true

	return function
}

func (function endingFunction) standingApart() endingFunction {
	function.apart = true

	return function
}

func (function endingFunction) makingEmpty() endingFunction {
	function.apart, function.empty = true, true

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

func (function endingFunction) constructing() endingFunction {
	function.constructs = true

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

func (function endingFunction) callingLater() endingFunction {
	function.later = true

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

func (function endingFunction) copying() endingFunction {
	function.converts, function.copies = true, true

	return function
}

func (function endingFunction) overriding() endingFunction {
	function.overrides = true

	return function
}

// behaving is a function that can change a list, a Set, a Map, a buffer or a field that was there before,
// or take a step of an iterator that was made elsewhere.
func behaving(way callbackWay) endingFunction {
	return endingFunction{
		clause: "", callbacks: way, leaves: false, converts: false, texts: false, apart: false, empty: false,
		overrides: false, species: false, constructs: false, deep: false, held: false, later: false,
		named: false, reveals: false, simple: false, calls: "", flattens: false, maps: false,
		indexed: false, copies: false, defines: false, plainFrom: settings.EmptyLength, raises: raisesNothing,
		events: "",
	}
}

// leaving is a function that changes none of these: its clause only reads them and gives a new value, or it
// changes what no loop is measured by. Such are the time of a Date, whose clause writes [[DateValue]] alone
// (https://tc39.es/ecma262/multipage/numbers-and-dates.html#sec-date.prototype.settime), the lastIndex of a
// regular expression (movesLastIndex), what a platform keeps, and Object.freeze, after which a list or a
// field stays as it is, and every write to it throws
// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-object.freeze).
func leaving(way callbackWay) endingFunction {
	function := behaving(way)
	function.leaves = true

	return function
}

// endingFunctions are the functions that end, by the name that libraryName gives.
// A function that is missing is undecided. emit is missing on purpose: it runs the listeners
// before it returns, and no rule follows them.
func endingFunctions() map[string]endingFunction {
	functions := map[string]endingFunction{}

	for _, group := range slices.Concat(
		listFunctions(), collectionFunctions(), bufferFunctions(), textFunctions(), numberFunctions(),
		languageFunctions(), timeFunctions(), objectFunctions(), promiseFunctions(), webFunctions(), pageFunctions(),
		exchangeFunctions(), canvasFunctions(), treeReaders(), stateReaders(),
	) {
		maps.Copy(functions, group.members())
	}

	addWhole(functions, slices.Concat(
		constructingFunctions(), symbolFunctions(), plainFunctions(), platformFunctions(), webConstructors(),
		pageConstructors(), objectConstructors(), nodeFunctions(), pageCollectionFunctions(),
	))

	return functions
}

// addWhole adds functions whose names have their owner already, and whose prefix is the whole address.
func addWhole(functions map[string]endingFunction, groups []endingGroup) {
	for _, group := range groups {
		function := group.behaviour
		function.clause = group.prefix

		for _, name := range listedNames(group.names) {
			functions[name] = function
		}
	}
}

// followedFunctions are all functions that end, by their names.
func followedFunctions() map[string]endingFunction {
	functions := endingFunctions()
	for _, group := range slices.Concat(writingFunctions(), pageWriters()) {
		maps.Copy(functions, group.members())
	}

	addWhole(functions, raisingConstructors())

	for _, name := range listedNames("scroll scrollBy scrollTo") {
		functions[name] = functions["Window"+memberSeparator+name]
	}

	return functions
}

// The clauses of functions of ECMAScript that several groups name.
const (
	arrayClauses   = "sec-array."
	jsonClauses    = "sec-json."
	objectClauses  = "sec-object."
	promiseClauses = "sec-promise."
	reflectClauses = "sec-reflect."
	textClauses    = "sec-string.prototype."
	weakSetClauses = "sec-weakset.prototype."
)

func listFunctions() []endingGroup {
	const lists, array = "Array ReadonlyArray", "sec-array.prototype."

	runs := leaving(runsCallbacks)
	gives, reads := leaving(givesCallbacks), leaving(readsCallbacks)
	changes, stores := behaving(readsCallbacks), behaving(keepsCallbacks)
	steps := behaving(runsCallbacks)

	return []endingGroup{
		{lists, array, "every find findIndex findLast findLastIndex forEach reduce reduceRight some", runs},
		{lists, array, "at entries includes indexOf keys lastIndexOf toReversed values", reads},
		{lists, array, "toSorted", runs.converting()},
		{arrayTypeName, array, sortMethod, steps.converting()},
		{arrayTypeName, array, "copyWithin pop reverse shift", changes},
		{arrayTypeName, array, "fill push unshift", stores},
		{arrayTypeName, array, spliceMethod, stores.makingSame()},
		{lists, array, "concat toSpliced with", gives.makingSame()},
		{lists, array, "filter", runs.makingSame()},
		{lists, array, sliceMethod, reads.makingSame()},
		{lists, array, "flatMap map", runs.makingSame().mapping()},
		{lists, array, flatMethod, reads.makingSame().flattening()},
		{lists, array, "join toString", reads.runningOwn()},
		{lists, array, toLocaleStringMember, reads.runningOwn().readingTrees().calling(toLocaleStringMember)},
		{arrayConstructorName, arrayClauses, fromMethod, runs.copying()},
		{arrayConstructorName, arrayClauses, "fromAsync", runs.copying().calling(thenMethod)},
		{
			iteratorTypeName,
			"sec-iterator.prototype.",
			"drop every filter find flatMap forEach map reduce some take toArray",
			steps.overriding().calling("next return"),
		},
		{arrayConstructorName, arrayClauses, "isArray", reads},
		{arrayConstructorName, arrayClauses, "of", gives},
		{iteratorConstructor, "sec-iterator.", "concat from zip zipKeyed", steps.converting()},
		{generatorTypeName, "sec-generator.prototype.", iteratorSteps, stores},
		{asyncGeneratorTypeName, "sec-asyncgenerator-prototype-", iteratorSteps, stores},
	}
}

// collectionFunctions are the functions of the collections with keys, and of what
// keeps functions or objects.
func collectionFunctions() []endingGroup {
	const (
		keyed, unkeyed, weak = "sec-map.prototype.", "sec-set.prototype.", "sec-weakmap.prototype."
		stacks, asyncStacks  = "sec-disposablestack.prototype.", "sec-asyncdisposablestack.prototype."
	)

	runs, reads, defers := leaving(runsCallbacks), leaving(readsCallbacks), leaving(defersCallbacks)
	changes, stores := behaving(readsCallbacks), behaving(keepsCallbacks)
	fills := behaving(runsCallbacks)

	return []endingGroup{
		{mapTypeName, keyed, "clear delete", changes},
		{mapTypeName, keyed, "entries get has keys values", reads},
		{mapTypeName, keyed, setMethod, stores},
		{readonlyMapTypeName, keyed, "entries get has keys values", reads},
		{"Map ReadonlyMap", keyed, "forEach", runs},
		{weakMapTypeName, weak, deleteMethod, changes},
		{weakMapTypeName, weak, "get has", reads},
		{weakMapTypeName, weak, setMethod, stores},
		{setTypeName, unkeyed, addMethod, stores},
		{setTypeName, unkeyed, "clear delete", changes},
		{setTypeName, unkeyed, "entries has keys values", reads},
		{readonlySetTypeName, unkeyed, "entries has keys values", reads},
		{everySet, unkeyed, "forEach", runs},
		{everySet, unkeyed, "difference intersection isDisjointFrom isSubsetOf isSupersetOf symmetricDifference " +
			"union", leaving(givesCallbacks).runningOwn().calling("has keys next")},
		{weakSetTypeName, weakSetClauses, addMethod, stores},
		{weakSetTypeName, weakSetClauses, deleteMethod, changes},
		{weakSetTypeName, weakSetClauses, hasMethod, reads},
		{"WeakRef", "sec-weak-ref.prototype.", "deref", reads},
		{disposableStack, stacks, "adopt defer", stores.callingLater()},
		{disposableStack, stacks, "move use", stores},
		{disposableStack, stacks, "dispose", stores.runningHeld()},
		{asyncDisposableStack, asyncStacks, "adopt defer", stores.callingLater()},
		{asyncDisposableStack, asyncStacks, "move use", stores},
		{asyncDisposableStack, asyncStacks, "disposeAsync", stores.runningHeld()},
		{mapTypeName, keyed, getOrInsertMethod, stores},
		{mapTypeName, keyed, getOrInsertComputedMethod, fills},
		{weakMapTypeName, weak, getOrInsertMethod, stores},
		{weakMapTypeName, weak, getOrInsertComputedMethod, fills},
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

	runs, converting := leaving(runsCallbacks).converting(), leaving(readsCallbacks).converting()
	changes := behaving(readsCallbacks).converting()

	return []endingGroup{
		{
			typedArrayNames(),
			clause,
			"every find findIndex findLast findLastIndex forEach reduce reduceRight some toSorted",
			runs,
		},
		{typedArrayNames(), clause, sortMethod, behaving(runsCallbacks).converting()},
		{
			typedArrayNames(),
			clause,
			"at entries includes indexOf keys lastIndexOf toReversed values with",
			converting,
		},
		{typedArrayNames(), clause, "copyWithin fill reverse set", changes},
		{typedArrayNames(), clause, "filter map", runs.makingSame()},
		{typedArrayNames(), clause, "slice subarray", converting.makingSame()},
		{typedArrayNames(), clause, "join toLocaleString toString", converting.runningOwn()},
		{named(typedArrayNames(), "Constructor"), "sec-%typedarray%.", fromMethod, runs},
		{named(typedArrayNames(), "Constructor"), "sec-%typedarray%.", "of", converting},
		{uint8ArrayTypeName, "sec-uint8array.prototype.", "setFromBase64 setFromHex", changes},
		{uint8ArrayTypeName, "sec-uint8array.prototype.", "toBase64 toHex", converting},
		{"Uint8ArrayConstructor", "sec-uint8array.", "fromBase64 fromHex", converting},
		{
			"ArrayBuffer", "sec-arraybuffer.prototype.", "resize transfer transferToFixedLength",
			changes.makingSame(),
		},
		{"ArrayBuffer", "sec-arraybuffer.prototype.", sliceMethod, converting.makingSame()},
		{"ArrayBufferConstructor", "sec-arraybuffer.", "isView", converting},
		{"SharedArrayBuffer", "sec-sharedarraybuffer.prototype.", "grow", changes.makingSame()},
		{"SharedArrayBuffer", "sec-sharedarraybuffer.prototype.", sliceMethod, converting.makingSame()},
		{"DataView", "sec-dataview.prototype.", "getBigInt64 getBigUint64 getFloat16 getFloat32 " +
			"getFloat64 getInt16 getInt32 getInt8 getUint16 getUint32 getUint8", converting},
		{"DataView", "sec-dataview.prototype.", "setBigInt64 setBigUint64 setFloat16 setFloat32 setFloat64 " +
			"setInt16 setInt32 setInt8 setUint16 setUint32 setUint8", changes},
		{"Atomics", "sec-atomics.", "add and compareExchange exchange or store sub xor", changes},
		{"Atomics", "sec-atomics.", "isLockFree load notify pause waitAsync", converting},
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
	converting := leaving(readsCallbacks).converting()

	return []endingGroup{
		{stringObject, textClauses, "at charAt charCodeAt codePointAt concat endsWith includes indexOf " +
			"isWellFormed lastIndexOf localeCompare normalize padEnd padStart repeat slice startsWith substring " +
			"toLocaleLowerCase toLocaleUpperCase toLowerCase toString toUpperCase toWellFormed trim trimEnd " +
			"trimStart valueOf", converting.runningOwn()},
		{
			stringObject,
			textClauses,
			"match search",
			converting.runningOwn().calling(matching()),
		},
		{
			stringObject,
			textClauses,
			"matchAll split",
			converting.runningOwn().calling(matching()).constructing(),
		},
		{
			stringObject,
			textClauses,
			"replace replaceAll",
			leaving(runsCallbacks).runningOwn().calling(matching()),
		},
		{stringObject, textClauses, "anchor big blink bold fixed fontcolor fontsize italics link small strike " +
			"sub substr sup", converting.runningOwn()},
		{stringConstructorName, "sec-string.", "fromCharCode fromCodePoint raw", converting},
		{symbolConstructorName, "sec-symbol.", "for keyFor", converting},
		{symbolTypeName, "sec-symbol.prototype.", "toString valueOf", converting},
		{
			regularExpressionName,
			"sec-regexp.prototype.",
			"exec test",
			converting.runningOwn().calling(matching()),
		},
		{"RegExpConstructor", "sec-regexp.", "escape", converting},
		{"DateConstructor", "sec-date.", "now parse UTC", converting},
		{dateObject, settings.TemporalAddress + "#sec-date.prototype.", "toTemporalInstant", converting.runningOwn()},
		{dateObject, "sec-date.prototype.", "getDate getDay getFullYear getHours getMilliseconds getMinutes " +
			"getMonth getSeconds getTime getTimezoneOffset getUTCDate getUTCDay getUTCFullYear getUTCHours " +
			"getUTCMilliseconds getUTCMinutes getUTCMonth getUTCSeconds setDate setFullYear setHours " +
			"setMilliseconds setMinutes setMonth setSeconds setTime setUTCDate setUTCFullYear setUTCHours " +
			"setUTCMilliseconds setUTCMinutes setUTCMonth setUTCSeconds toDateString toISOString toJSON " +
			"toLocaleDateString toLocaleString toLocaleTimeString toString toTimeString toUTCString " +
			"valueOf", converting.runningOwn()},
	}
}

// numberFunctions are the functions of Number, Math and BigInt.
func numberFunctions() []endingGroup {
	converting := leaving(readsCallbacks).converting()

	return []endingGroup{
		{"NumberConstructor", "sec-number.", "isFinite isInteger isNaN isSafeInteger parseFloat " +
			"parseInt", converting},
		{
			numberObject,
			"sec-number.prototype.",
			"toExponential toFixed toLocaleString toPrecision toString valueOf",
			converting,
		},
		{
			"Math",
			"sec-math.",
			"abs acos acosh asin asinh atan atan2 atanh cbrt ceil clz32 cos cosh exp expm1 f16round floor fround " +
				"hypot imul log log10 log1p log2 max min pow random round sign sin sinh sqrt sumPrecise tan tanh " +
				"trunc",
			converting,
		},
		{bigIntegerTypeName, "sec-bigint.prototype.", "toLocaleString toString valueOf", converting},
		{"BigIntConstructor", "sec-bigint.", "asIntN asUintN", converting},
	}
}

// languageFunctions are the functions of ECMA-402, the internationalization of
// ECMAScript, and of Temporal.
func languageFunctions() []endingGroup {
	const (
		clause     = settings.InternationalizationAddress + "#sec-intl."
		formatting = "format formatToParts resolvedOptions"

		supportedLocales = "supportedLocalesOf"
	)

	converting := leaving(readsCallbacks).converting()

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
		{"Segments", settings.InternationalizationAddress + "#sec-%intlsegmentsprototype%.", "containing", converting},
		{"Locale", clause + "locale.prototype.", "getCalendars getCollations getHourCycles getNumberingSystems " +
			"getTextInfo getTimeZones getWeekInfo maximize minimize toString", converting},
		{"CollatorConstructor", clause + "collator.", supportedLocales, converting},
		{"DateTimeFormatConstructor", clause + "datetimeformat.", supportedLocales, converting},
		{"DisplayNames", clause + "displaynames.", supportedLocales, converting},
		{"DurationFormat", clause + "durationformat.", supportedLocales, converting},
		{"ListFormat", clause + "listformat.", supportedLocales, converting},
		{"NumberFormatConstructor", clause + "numberformat.", supportedLocales, converting},
		{"PluralRulesConstructor", clause + "pluralrules.", supportedLocales, converting},
		{"RelativeTimeFormat", clause + "relativetimeformat.", supportedLocales, converting},
		{"Segmenter", clause + "segmenter.", supportedLocales, converting},
	}
}

// timeFunctions are the functions of Temporal. They read the fields of the objects that they get
// (https://tc39.es/proposal-temporal/#sec-temporal-preparecalendarfields).
func timeFunctions() []endingGroup {
	const (
		clause  = settings.TemporalAddress + "#sec-temporal."
		texts   = " toJSON toLocaleString toString valueOf"
		changes = "add equals since subtract until with"
		making  = "compare from"
	)

	converting := leaving(readsCallbacks).converting().readingTrees()

	return []endingGroup{
		{
			"Now", clause + "now.",
			"instant plainDateISO plainDateTimeISO plainTimeISO timeZoneId zonedDateTimeISO", converting,
		},
		{"Duration", clause + "duration.prototype.", "abs add negated round subtract total with" + texts, converting},
		{"DurationConstructor", clause + "duration.", making, converting},
		{
			"Instant", clause + "instant.prototype.", "add equals round since subtract toZonedDateTimeISO " +
				"until" + texts,
			converting,
		},
		{"InstantConstructor", clause + "instant.", making + " fromEpochMilliseconds " +
			"fromEpochNanoseconds", converting},
		{
			"PlainDate", clause + "plaindate.prototype.",
			changes + " toPlainDateTime toPlainMonthDay toPlainYearMonth toZonedDateTime " +
				"withCalendar" + texts, converting,
		},
		{"PlainDateConstructor", clause + "plaindate.", making, converting},
		{
			"PlainDateTime", clause + "plaindatetime.prototype.",
			changes + " round toPlainDate toPlainTime toZonedDateTime withCalendar withPlainTime" + texts, converting,
		},
		{"PlainDateTimeConstructor", clause + "plaindatetime.", making, converting},
		{"PlainMonthDay", clause + "plainmonthday.prototype.", "equals toPlainDate with" + texts, converting},
		{"PlainMonthDayConstructor", clause + "plainmonthday.", fromMethod, converting},
		{"PlainTime", clause + "plaintime.prototype.", changes + " round" + texts, converting},
		{"PlainTimeConstructor", clause + "plaintime.", making, converting},
		{"PlainYearMonth", clause + "plainyearmonth.prototype.", changes + " toPlainDate" + texts, converting},
		{"PlainYearMonthConstructor", clause + "plainyearmonth.", making, converting},
		{
			"ZonedDateTime", clause + "zoneddatetime.prototype.",
			changes + " getTimeZoneTransition round startOfDay toInstant toPlainDate toPlainDateTime toPlainTime " +
				"withCalendar withPlainTime withTimeZone" + texts, converting,
		},
		{"ZonedDateTimeConstructor", clause + "zoneddatetime.", making, converting},
	}
}

func objectFunctions() []endingGroup {
	runs, gives, reads := leaving(runsCallbacks), leaving(givesCallbacks), leaving(readsCallbacks)

	return []endingGroup{
		{
			objectConstructorName, objectClauses, "getOwnPropertyDescriptor getOwnPropertyDescriptors getPrototypeOf",
			gives.revealing(),
		},
		{reflectObject, reflectClauses, "get getOwnPropertyDescriptor getPrototypeOf", gives.revealing()},
		{reflectObject, reflectClauses, "has isExtensible ownKeys preventExtensions", reads.converting()},
		{errorConstructorName, "sec-error.", "isError", reads},
		{jsonObject, jsonClauses, "isRawJSON rawJSON", reads.converting()},
		{objectConstructorName, objectClauses, "assign", behaving(givesCallbacks).converting()},
		{objectConstructorName, objectClauses, "entries values", gives.converting()},
		{objectConstructorName, objectClauses, "getOwnPropertyNames getOwnPropertySymbols hasOwn is isExtensible " +
			"isFrozen isSealed keys", reads.converting()},
		{objectConstructorName, objectClauses, "fromEntries", gives.copying().naming()},
		{objectConstructorName, objectClauses, "freeze preventExtensions seal", gives},
		{objectConstructorName, objectClauses, groupByMethod, runs.copying().naming()},
		{"MapConstructor", "sec-map.", groupByMethod, runs.copying()},
		{
			objectTypeName,
			"sec-object.prototype.",
			"hasOwnProperty isPrototypeOf propertyIsEnumerable toLocaleString toString " +
				valueOfMember,
			reads.runningOwn(),
		},
		{booleanTypeName, "sec-boolean.prototype.", valueOfMember, reads},
		{typedArrayNames(), "sec-object.prototype.", valueOfMember, reads},
		{functionTypeName, "sec-function.prototype.", toStringMember, reads},
		{jsonObject, jsonClauses, "parse", runs.converting().readingTrees().indexing().naming()},
		{jsonObject, jsonClauses, "stringify", runs.converting().readingTrees().indexing()},
	}
}

func promiseFunctions() []endingGroup {
	running := leaving(runsCallbacks).runningOwn().calling(thenMethod)

	return []endingGroup{
		{promiseConstructorName, promiseClauses, "all allSettled any race", running.copying().makingSame()},
		{promiseConstructorName, promiseClauses, "reject", leaving(givesCallbacks).makingSame()},
		{
			promiseConstructorName, promiseClauses, "resolve",
			leaving(givesCallbacks).runningOwn().calling(thenMethod).makingSame(),
		},
		{promiseConstructorName, promiseClauses, "try", running.makingSame()},
		{"Promise", "sec-promise.prototype.", "catch finally then", running.makingSame()},
		{"PromiseLike", "sec-promise.prototype.", thenMethod, running.makingSame()},
		{
			promiseConstructorName, settings.AwaitDictionaryAddress + "#sec-promise.", "allKeyed allSettledKeyed",
			running.makingSame().naming(),
		},
	}
}

// constructingFunctions are the constructors, also called without new. The prefix
// is the whole clause.
func constructingFunctions() []endingGroup {
	const constructors = settings.InternationalizationAddress + "#sec-constructor-properties-of-the-intl-object"

	runs, keeps, reads := leaving(runsCallbacks), leaving(keepsCallbacks), leaving(readsCallbacks)

	return []endingGroup{
		{"", "sec-string-constructor-string-value", "StringConstructor.call " +
			"StringConstructor.new", reads.runningOwn()},
		{"", "sec-number-constructor-number-value", "NumberConstructor.call " +
			"NumberConstructor.new", reads.runningOwn()},
		{"", "sec-boolean-constructor-boolean-value", "BooleanConstructor.call BooleanConstructor.new", reads},
		{"", "sec-bigint-constructor-number-value", "BigIntConstructor.call", reads.runningOwn()},
		{"", "sec-symbol-description", "SymbolConstructor.call", reads.converting()},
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
			leaving(defersCallbacks),
		},
		{
			"",
			"sec-suppressederror",
			"SuppressedErrorConstructor.call SuppressedErrorConstructor.new",
			keeps.converting(),
		},
		{"", "sec-typedarray-constructors", named(typedArrayNames(), "Constructor.new"), keeps.converting()},
		{"", "sec-arraybuffer-length", "ArrayBufferConstructor.new", reads.converting()},
		{"", "sec-sharedarraybuffer-length", "SharedArrayBufferConstructor.new", reads.converting()},
		{"", "sec-dataview-buffer-byteoffset-bytelength", "DataViewConstructor.new", keeps.converting()},
		{"", constructors, "CollatorConstructor.call CollatorConstructor.new DateTimeFormatConstructor.call " +
			"DateTimeFormatConstructor.new DisplayNames.new DurationFormat.new ListFormat.new Locale.new " +
			"NumberFormatConstructor.call NumberFormatConstructor.new PluralRulesConstructor.new " +
			"RelativeTimeFormat.new Segmenter.new", reads.converting()},
		{"", settings.TemporalAddress + "#sec-constructor-properties-of-the-temporal-object", named(
			"Duration Instant PlainDate PlainDateTime PlainMonthDay PlainTime PlainYearMonth ZonedDateTime",
			"Constructor.new",
		), reads.converting()},
		{"", "sec-date", "DateConstructor.call DateConstructor.new", reads.runningOwn()},
		{"", "sec-regexp-pattern-flags", "RegExpConstructor.call RegExpConstructor.new", reads.runningOwn()},
		{"", "sec-error-message", "ErrorConstructor.call ErrorConstructor.new", keeps.converting().makingSimple()},
		{"", "sec-aggregate-error", "AggregateErrorConstructor.call " +
			"AggregateErrorConstructor.new", keeps.converting()},
		{"", "sec-nativeerror", "EvalErrorConstructor.call EvalErrorConstructor.new RangeErrorConstructor.call " +
			"RangeErrorConstructor.new ReferenceErrorConstructor.call ReferenceErrorConstructor.new " +
			"SyntaxErrorConstructor.call SyntaxErrorConstructor.new TypeErrorConstructor.call " +
			"TypeErrorConstructor.new URIErrorConstructor.call " +
			"URIErrorConstructor.new", keeps.converting().makingSimple()},
	}
}

// symbolFunctions are the functions whose name is a symbol of ECMAScript.
func symbolFunctions() []endingGroup {
	const (
		iterators = "ArrayIterator Generator IteratorObject MapIterator RegExpStringIterator SegmentIterator " +
			"SetIterator StringIterator"
		segments = settings.InternationalizationAddress + "#sec-%intlsegmentsprototype%-%symbol.iterator%"
	)

	runs, keeps, reads := leaving(runsCallbacks), leaving(keepsCallbacks), leaving(readsCallbacks)
	matches := reads.runningOwn().calling(matching())

	return []endingGroup{
		{"", "sec-array.prototype-%symbol.iterator%", named("Array ReadonlyArray", iteratorSuffix), keeps},
		{"", "sec-%typedarray%.prototype-%symbol.iterator%", named(typedArrayNames(), iteratorSuffix), keeps},
		{"", "sec-string.prototype-%symbol.iterator%", named(stringObject, iteratorSuffix), keeps},
		{"", "sec-map.prototype-%symbol.iterator%", named("Map ReadonlyMap", iteratorSuffix), keeps},
		{"", "sec-set.prototype-%symbol.iterator%", named(everySet, iteratorSuffix), keeps},
		{"", "sec-%iteratorprototype%-%symbol.iterator%", named(iterators, iteratorSuffix), keeps},
		{"", segments, named("Segments", iteratorSuffix), keeps},
		{"", "sec-createunmappedargumentsobject", named("IArguments", iteratorSuffix), keeps},
		{
			"", "sec-%asynciteratorprototype%-%symbol.asynciterator%",
			"AsyncGenerator.[Symbol.asyncIterator] AsyncIteratorObject.[Symbol.asyncIterator]", keeps,
		},
		{"", "sec-regexp.prototype-%symbol.match%", "RegExp.[Symbol.match]", matches},
		{"", "sec-regexp-prototype-%symbol.matchall%", "RegExp.[Symbol.matchAll]", matches.makingSame()},
		{
			"", "sec-regexp.prototype-%symbol.replace%", "RegExp.[Symbol.replace]",
			runs.runningOwn().calling(matching()),
		},
		{"", "sec-regexp.prototype-%symbol.search%", "RegExp.[Symbol.search]", matches},
		{"", "sec-regexp.prototype-%symbol.split%", "RegExp.[Symbol.split]", matches.makingSame()},
		{"", "sec-symbol.prototype-%symbol.toprimitive%", "Symbol.[Symbol.toPrimitive]", keeps},
		{"", "sec-date.prototype-%symbol.toprimitive%", "Date.[Symbol.toPrimitive]", reads.runningOwn()},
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
	converting := leaving(readsCallbacks).converting()

	return []endingGroup{
		{"", "sec-string.prototype.trimstart", "String.trimLeft", converting.runningOwn()},
		{"", "sec-string.prototype.trimend", "String.trimRight", converting.runningOwn()},
		{"", "sec-escape-string", "escape", converting},
		{"", "sec-unescape-string", "unescape", converting},
		{"", "sec-parsefloat-string", "parseFloat", converting},
		{"", "sec-parseint-string-radix", "parseInt", converting},
		{"", "sec-isnan-number", isNaNName, converting},
		{"", "sec-isfinite-number", isFiniteName, converting},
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
		iteratorClass:             true,
		asyncIteratorTypeName:     true,
		iterableName:              true,
		asyncIterableName:         true,
		iterableIteratorName:      true,
		asyncIterableIteratorName: true,
		"Disposable":              true,
		"AsyncDisposable":         true,
	}
}

// platformFunctions are functions of browsers and of Node.js, recognised by their
// declaration in the library of TypeScript or in the types of Node.js. A timer
// lets other work get its turn before it calls the function that it got, and a
// listener runs when something raises its event; the queues of queueMicrotask and
// process.nextTick let nothing else in.
//
// Missing on purpose, because they run code of the project before they return:
// emit, on, once and off of an EventEmitter, which raise newListener and
// removeListener, and define of the custom elements, whose reactions no rule follows.
func platformFunctions() []endingGroup {
	const (
		timers = settings.WebPagesAddress + "timers-and-user-prompts.html"
		frames = settings.WebPagesAddress + "imagebitmap-and-animations.html"
		node   = settings.NodeDocumentationAddress
		events = settings.DocumentAddress
	)

	runs, keeps, defers := leaving(runsCallbacks), leaving(keepsCallbacks), leaving(defersCallbacks)
	reads := leaving(readsCallbacks)

	return []endingGroup{
		{"", timers + "#dom-settimeout", inWindow("setTimeout"), defers},
		{"", timers + "#dom-setinterval", inWindow("setInterval"), defers},
		{"", timers + "#dom-cleartimeout", inWindow("clearTimeout"), reads},
		{"", timers + "#dom-clearinterval", inWindow("clearInterval"), reads},
		{"", timers + "#dom-queuemicrotask", inWindow("queueMicrotask"), runs},
		{"", frames + "#dom-animationframeprovider-requestanimationframe", "requestAnimationFrame " +
			"AnimationFrameProvider.requestAnimationFrame", defers},
		{"", frames + "#animationframeprovider-cancelanimationframe", "cancelAnimationFrame " +
			"AnimationFrameProvider.cancelAnimationFrame", reads},
		{"", node + "timers.html#setimmediatecallback-args", "setImmediate", defers},
		{"", node + "timers.html#clearimmediateimmediate", "clearImmediate", reads},
		{"", node + "process.html#processnexttickcallback-args", "Process.nextTick", runs},
		{"", events + "#dom-eventtarget-addeventlistener", addingListener, defers.converting()},
		{
			"",
			events + "#dom-eventtarget-removeeventlistener",
			listenerPrefix + "removeEventListener",
			reads.converting(),
		},
		{"", events + "#dom-eventtarget-eventtarget", "EventTarget.new", keeps},
		{"", events + "#dom-event-event", "Event.new", keeps.converting()},
	}
}

// inWindow are the names of a function of the global object: that of the function, and that of
// the member of the object window.
func inWindow(name string) string { return name + " WindowOrWorkerGlobalScope." + name }

// listenerPrefix is the interface that every object with listeners inherits from.
const (
	listenerPrefix = "EventTarget."
	addingListener = listenerPrefix + "addEventListener"
)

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

	keeps, reads := leaving(keepsCallbacks), leaving(readsCallbacks)

	return []endingGroup{
		{
			"Console", settings.ConsoleAddress + "#",
			"assert clear count countReset debug dir dirxml error group groupCollapsed groupEnd info log table " +
				"time timeEnd timeLog trace warn",
			reads.runningOwn().readingTrees(),
		},
		{parentTypeName, document + "parentnode-", "querySelector querySelectorAll", reads.finding()},
		{"Document NonElementParentNode", document + "nonelementparentnode-", "getElementById", reads.finding()},
		{
			searchParametersName, address + "urlsearchparams-", "get getAll has",
			reads.converting(),
		},
		{
			searchParametersName, address + "urlsearchparams-", "append delete set sort",
			behaving(readsCallbacks).converting(),
		},
		{"Body", fetching + "dom-body-", "arrayBuffer blob bytes formData json text", reads},
		{performanceTypeName, settings.HighResolutionTimeAddress + "#dom-performance-", "now", keeps},
	}
}

// webConstructors are the constructors and the plain functions of webFunctions.
// The prefix is the whole address.
func webConstructors() []endingGroup {
	const (
		address  = settings.UniformResourceLocatorAddress + "#"
		fetching = settings.FetchAddress + "#"
	)

	keeps := leaving(keepsCallbacks)

	return []endingGroup{
		{"", address + "dom-url-url", "URL.new", keeps.converting()},
		{"", address + "dom-urlsearchparams-urlsearchparams", "URLSearchParams.new", keeps.runningOwn()},
		{"", fetching + "dom-response", "Response.new", keeps.runningOwn()},
		{"", fetching + "dom-response-json", "Response.json", leaving(readsCallbacks).runningOwn().readingTrees()},
		{"", fetching + "dom-global-fetch", inWindow("fetch"), keeps.runningOwn()},
		{
			"", settings.WebPagesAddress + "structured-data.html#dom-structuredclone", inWindow(cloneFunction),
			leaving(readsCallbacks).converting().readingTrees(),
		},
	}
}
