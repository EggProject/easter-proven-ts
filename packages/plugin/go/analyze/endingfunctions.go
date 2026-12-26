package analyze

import (
	"slices"
	"strings"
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
// specification, apart from the code of the project that it runs.
type endingFunction struct {
	// clause is the clause of the specification that shows it: a clause of
	// ECMAScript (https://tc39.es/ecma262/), or a full address.
	clause    string
	callbacks callbackWay
	// converts says that it converts or reads what it gets, so that toString,
	// valueOf, toJSON, an accessor or an iterator of the project runs.
	converts bool
	// overrides says that it calls other methods of the object, which a class of
	// the project can override.
	overrides bool
	// species says that it makes a new object with the constructor of the object.
	species bool
	// live says that it also gives the callback the elements that are added while
	// it runs.
	live bool
	// deep says that it reads the members of the members too.
	deep bool
}

// endingGroup are functions of the same interfaces that behave alike. The clause
// of each one is the prefix and its name in small letters.
type endingGroup struct {
	owners, prefix, names string
	behaviour             endingFunction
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

func behaving(way callbackWay) endingFunction {
	return endingFunction{clause: "", callbacks: way, converts: false, overrides: false, species: false, live: false, deep: false}
}

func liveBehaviour() endingFunction {
	live := behaving(runsCallbacks)
	live.live = true

	return live
}

// endingFunctions are the functions that end, by the name that libraryName gives.
// A function that is missing is undecided. dispatchEvent, abort, emit and click
// are missing on purpose: they run the listeners before they return.
func endingFunctions() map[string]endingFunction {
	functions := map[string]endingFunction{}

	for _, group := range slices.Concat(listFunctions(), textFunctions(), objectFunctions(), promiseFunctions()) {
		for owner := range strings.FieldsSeq(group.owners) {
			for name := range strings.FieldsSeq(group.names) {
				function := group.behaviour
				function.clause = group.prefix + strings.ToLower(name)
				functions[owner+"."+name] = function
			}
		}
	}

	for _, function := range slices.Concat(constructingFunctions(), plainFunctions(), platformFunctions()) {
		for name := range strings.FieldsSeq(function.names) {
			listed := function.behaviour
			listed.clause = function.prefix
			functions[name] = listed
		}
	}

	return functions
}

func listFunctions() []endingGroup {
	const lists, array = "Array ReadonlyArray", "sec-array.prototype."

	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{lists, array, "at entries every find findIndex findLast findLastIndex forEach includes indexOf keys " +
			"lastIndexOf reduce reduceRight some toReversed values", runs},
		{lists, array, "toSorted", runs.converting()},
		{"Array", array, "sort", runs.converting()},
		{"Array", array, "copyWithin fill pop push reverse shift unshift", keeps},
		{"Array", array, "splice", keeps.makingSame()},
		{lists, array, "concat toSpliced with", keeps.makingSame()},
		{lists, array, "filter flat flatMap map slice", runs.makingSame()},
		{lists, array, "join toLocaleString toString", runs.runningOwn()},
		{"ArrayConstructor", "sec-array.", "from", runs.converting()},
		{"ArrayConstructor", "sec-array.", "isArray of", keeps},
		{"Map", "sec-map.prototype.", "clear delete entries get has keys set values", keeps},
		{"ReadonlyMap", "sec-map.prototype.", "entries get has keys values", keeps},
		{"Map ReadonlyMap", "sec-map.prototype.", "forEach", liveBehaviour()},
		{"WeakMap", "sec-weakmap.prototype.", "delete get has set", keeps},
		{"Set", "sec-set.prototype.", "add clear delete entries has keys values", keeps},
		{"ReadonlySet", "sec-set.prototype.", "entries has keys values", keeps},
		{"Set ReadonlySet", "sec-set.prototype.", "forEach", liveBehaviour()},
		{"Set ReadonlySet", "sec-set.prototype.", "difference intersection isDisjointFrom isSubsetOf isSupersetOf " +
			"symmetricDifference union", keeps.runningOwn()},
		{"WeakSet", "sec-weakset.prototype.", "add delete has", keeps},
		{"Generator", "sec-generator.prototype.", "next return throw", keeps},
		{"AsyncGenerator", "sec-asyncgenerator-prototype-", "next return throw", keeps},
	}
}

func textFunctions() []endingGroup {
	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{"String", "sec-string.prototype.", "at charAt charCodeAt codePointAt concat endsWith includes indexOf " +
			"isWellFormed lastIndexOf localeCompare match matchAll normalize padEnd padStart repeat replace replaceAll " +
			"search slice split startsWith substr substring toLocaleLowerCase toLocaleUpperCase toLowerCase toString " +
			"toUpperCase toWellFormed trim trimEnd trimStart valueOf", converting.runningOwn()},
		{"StringConstructor", "sec-string.", "fromCharCode fromCodePoint raw", converting},
		{"NumberConstructor", "sec-number.", "isFinite isInteger isNaN isSafeInteger parseFloat parseInt", converting},
		{"Number", "sec-number.prototype.", "toExponential toFixed toLocaleString toPrecision toString valueOf", converting},
		{"Math", "sec-math.", "abs acos acosh asin asinh atan atan2 atanh cbrt ceil clz32 cos cosh exp expm1 floor fround " +
			"hypot imul log log10 log1p log2 max min pow random round sign sin sinh sqrt tan tanh trunc", converting},
		{"BigInt", "sec-bigint.prototype.", "toLocaleString toString valueOf", converting},
		{"BigIntConstructor", "sec-bigint.", "asIntN asUintN", converting},
		{"SymbolConstructor", "sec-symbol.", "for keyFor", converting},
		{"Symbol", "sec-symbol.prototype.", "toString valueOf", converting},
		{"RegExp", "sec-regexp.prototype.", "exec test toString", converting.runningOwn()},
		{"DateConstructor", "sec-date.", "now parse UTC", converting},
		{"Date", "sec-date.prototype.", "getDate getDay getFullYear getHours getMilliseconds getMinutes getMonth " +
			"getSeconds getTime getTimezoneOffset getUTCDate getUTCDay getUTCFullYear getUTCHours getUTCMilliseconds " +
			"getUTCMinutes getUTCMonth getUTCSeconds setDate setFullYear setHours setMilliseconds setMinutes setMonth " +
			"setSeconds setTime setUTCDate setUTCFullYear setUTCHours setUTCMilliseconds setUTCMinutes setUTCMonth " +
			"setUTCSeconds toDateString toISOString toJSON toLocaleDateString toLocaleString toLocaleTimeString toString " +
			"toTimeString toUTCString valueOf", converting.runningOwn()},
	}
}

func objectFunctions() []endingGroup {
	runs, keeps := behaving(runsCallbacks), behaving(keepsCallbacks)

	return []endingGroup{
		{"ObjectConstructor", "sec-object.", "assign entries fromEntries getOwnPropertyNames getOwnPropertySymbols " +
			"hasOwn is isExtensible isFrozen isSealed keys values", keeps.converting()},
		{"ObjectConstructor", "sec-object.", "freeze preventExtensions seal", keeps},
		{"ObjectConstructor", "sec-object.", "groupBy", runs.converting()},
		{"MapConstructor", "sec-map.", "groupBy", runs.converting()},
		{"Object", "sec-object.prototype.", "hasOwnProperty isPrototypeOf propertyIsEnumerable toLocaleString toString " +
			"valueOf", runs.runningOwn()},
		{"Boolean", "sec-boolean.prototype.", "valueOf", runs},
		{"JSON", "sec-json.", "parse stringify", runs.runningOwn().readingTrees()},
		{"Error", "sec-error.prototype.", "toString", runs.runningOwn()},
	}
}

func promiseFunctions() []endingGroup {
	running := behaving(runsCallbacks).runningOwn()

	return []endingGroup{
		{"PromiseConstructor", "sec-promise.", "all allSettled any race reject resolve try", running.makingSame()},
		{"Promise", "sec-promise.prototype.", "catch finally then", running.makingSame()},
		{"PromiseLike", "sec-promise.prototype.", "then", running.makingSame()},
	}
}

// constructingFunctions are the constructors, also called without new. The prefix
// is the whole clause.
func constructingFunctions() []endingGroup {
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
		{"", "sec-promise-executor", "PromiseConstructor.new", runs},
		{"", "sec-date", "DateConstructor.call DateConstructor.new", runs.runningOwn()},
		{"", "sec-regexp-pattern-flags", "RegExpConstructor.call RegExpConstructor.new", runs.runningOwn()},
		{"", "sec-error-message", "ErrorConstructor.call ErrorConstructor.new", runs.converting()},
		{"", "sec-aggregate-error", "AggregateErrorConstructor.call AggregateErrorConstructor.new", keeps.converting()},
		{"", "sec-nativeerror", "EvalErrorConstructor.call EvalErrorConstructor.new RangeErrorConstructor.call " +
			"RangeErrorConstructor.new ReferenceErrorConstructor.call ReferenceErrorConstructor.new " +
			"SyntaxErrorConstructor.call SyntaxErrorConstructor.new TypeErrorConstructor.call TypeErrorConstructor.new " +
			"URIErrorConstructor.call URIErrorConstructor.new", runs.converting()},
	}
}

// plainFunctions are the functions of the global object of ECMAScript.
func plainFunctions() []endingGroup {
	converting := behaving(runsCallbacks).converting()

	return []endingGroup{
		{"", "sec-parsefloat-string", "parseFloat", converting},
		{"", "sec-parseint-string-radix", "parseInt", converting},
		{"", "sec-isnan-number", "isNaN", converting},
		{"", "sec-isfinite-number", "isFinite", converting},
		{"", "sec-encodeuri-uri", "encodeURI", converting},
		{"", "sec-encodeuricomponent-uricomponent", "encodeURIComponent", converting},
		{"", "sec-decodeuri-encodeduri", "decodeURI", converting},
		{"", "sec-decodeuricomponent-encodeduricomponent", "decodeURIComponent", converting},
	}
}

// platformFunctions are functions of browsers and of Node.js. A timer lets other
// work get its turn before it calls the function that it got; the queues of
// queueMicrotask and process.nextTick do not.
func platformFunctions() []endingGroup {
	const (
		timers = "https://html.spec.whatwg.org/multipage/timers-and-user-prompts.html"
		node   = "https://nodejs.org/api/"
	)

	runs, keeps, defers := behaving(runsCallbacks), behaving(keepsCallbacks), behaving(defersCallbacks)

	return []endingGroup{
		{"", timers + "#dom-settimeout", "setTimeout", defers},
		{"", timers + "#dom-setinterval", "setInterval", defers},
		{"", timers + "#dom-cleartimeout", "clearTimeout", keeps},
		{"", timers + "#dom-clearinterval", "clearInterval", keeps},
		{"", timers + "#dom-queuemicrotask", "queueMicrotask", runs},
		{"", node + "timers.html#setimmediatecallback-args", "setImmediate", defers},
		{"", node + "process.html#processnexttickcallback-args", "Process.nextTick", runs},
	}
}
