package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The helpers of the checks that keep a loop from being endless. sizeOf gives the
// number of elements of a value, and grew throws. steps reads an iterable and counts,
// callback counts the calls of a function, limit checks a value that a loop reads, and
// typed checks that a value is what its type says.
const (
	sizeHelper     = "_sizeOf"
	grewHelper     = "_grew"
	stepsHelper    = "_steps"
	callbackHelper = "_callback"
	limitHelper    = "_limit"
	typedHelper    = "_typed"
)

// stateBase begins the names of the variables that the checks declare.
const stateBase = "_state"

// longestArray is the largest length of an array, and more than an engine gives a Set or
// a Map
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-properties-of-array-instances).
const longestArray = 1<<32 - 1

// guardSizes writes the checks of the loops and traversals of a node and of those below
// it: the ones outside first, so that insertClosing closes them last.
func (analyzer *Analyzer) guardSizes(edits *fileEdits, node *shimast.Node) {
	guards := analyzer.guards

	if held := guards.rounds[node]; held != nil {
		analyzer.guardRounds(edits, node, held)
	}

	if limits := guards.reads[node]; limits != nil {
		analyzer.guardLimits(edits, node, limits)
	}

	if held := guards.steps[node]; held != nil {
		edits.checksSteps = true
		edits.wrap(node, edits.prefix+stepsHelper+"((", "), "+analyzer.guardedName(edits, held))
		edits.insertClosing(held.End(), "), (held: any): any => (held")
	}

	if guard, isGuarded := guards.types[node]; isGuarded {
		edits.checksTypes = true
		edits.wrap(node, edits.prefix+typedHelper+"(", argumentSeparator+strconv.FormatBool(guard == isText)+
			argumentSeparator+analyzer.guardedName(edits, node))
	}

	if guards.callbacks[node] {
		analyzer.guardCallback(edits, node)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		analyzer.guardSizes(edits, part)

		return false
	})
}

// guardedName renders the arguments that name a value and its place in a violation.
func (analyzer *Analyzer) guardedName(edits *fileEdits, held *shimast.Node) string {
	return javaScriptString(nodeText(edits.file, held)) + argumentSeparator +
		javaScriptString(analyzer.location(edits.file, held)) + ")"
}

// wrap inserts text around a node.
func (edits *fileEdits) wrap(node *shimast.Node, before, behind string) {
	edits.insert(skipTrivia(edits.file.Text(), node.Pos()), before)
	edits.insertClosing(node.End(), behind)
}

// wrapLoop declares a variable in front of a loop, also of its labels, in a block of its
// own.
func (edits *fileEdits) wrapLoop(loop *shimast.Node, declaration string) {
	statement := loop
	for statement.Parent.Kind == shimast.KindLabeledStatement {
		statement = statement.Parent
	}

	edits.wrap(statement, "{ let "+declaration+"; ", " }")
}

// guardRounds counts the rounds of a for...of statement. An array, a Set or a Map that
// gets no element has at most as many rounds as elements at the start.
func (analyzer *Analyzer) guardRounds(edits *fileEdits, loop, held *shimast.Node) {
	edits.checksSizes = true
	name := edits.stateName()
	value, rounds := name+"_value", name+"_rounds"

	edits.wrapLoop(loop, value+": any, "+rounds+" = 0")

	place := analyzer.guardedName(edits, held)
	edits.wrap(held, "("+value+" = (", "), "+rounds+" = "+edits.prefix+sizeHelper+"("+value+argumentSeparator+place+
		argumentSeparator+value+")")

	check := "if (--" + rounds + " < 0) { " + edits.prefix + grewHelper + "(" + place + "; } "

	body := loop.Statement()
	if body.Kind == shimast.KindBlock {
		edits.insert(skipTrivia(edits.file.Text(), body.Pos())+len("{"), " "+check)
	} else {
		edits.wrap(body, "{ "+check, " }")
	}
}

// guardLimits checks the values that a loop reads as its limits. Reads of one value
// share the last value that was read.
func (analyzer *Analyzer) guardLimits(edits *fileEdits, loop *shimast.Node, limits map[*shimast.Node]limitGuard) {
	edits.checksLimits = true

	reads := make([]*shimast.Node, 0, len(limits))
	for read := range limits {
		reads = append(reads, read)
	}

	slices.SortFunc(reads, func(first, second *shimast.Node) int { return first.End() - second.End() })

	names, declaration := map[string]string{}, ""

	for _, read := range reads {
		text := nodeText(edits.file, read)
		if names[text] != "" {
			continue
		}

		if declaration != "" {
			declaration += argumentSeparator
		}

		names[text] = edits.stateName()
		declaration += names[text] + ": any = " + firstLimit(read, limits[read])
	}

	edits.wrapLoop(loop, declaration)

	for _, read := range reads {
		state := names[nodeText(edits.file, read)]
		edits.wrap(read, "("+state+" = "+edits.prefix+limitHelper+"(", argumentSeparator+state+argumentSeparator+
			strconv.Itoa(int(limits[read]))+argumentSeparator+analyzer.guardedName(edits, read)+")")
	}
}

// firstLimit is the limit before the first read: the largest length there is, or a
// number that every other one passes.
func firstLimit(read *shimast.Node, direction limitGuard) string {
	switch {
	case direction == staysSame:
		return undefinedText
	case read.Name().Text() == lengthProperty:
		return strconv.Itoa(longestArray)
	case direction == neverRises:
		return "Infinity"
	default:
		return "-Infinity"
	}
}

// guardCallback counts the calls that forEach of a Set or a Map makes.
func (analyzer *Analyzer) guardCallback(edits *fileEdits, call *shimast.Node) {
	edits.checksCallbacks = true

	callback := call.Arguments()[settings.FirstArgument]
	held := skipOuter(call.Expression()).Expression()

	edits.wrap(call, edits.prefix+callbackHelper+"((", "), "+analyzer.guardedName(edits, held))
	edits.insertClosing(held.End(), "), (held: any, counted: any): any => (held")
	edits.wrap(callback, "counted(", ")")
}

// stateName is a new name for the state of a check.
func (edits *fileEdits) stateName() string {
	edits.states++

	return edits.prefix + stateBase + strconv.Itoa(edits.states)
}

// guardHelpersSource generates the helpers of the checks that keep a loop from being
// endless. The error has the name of every violation, so a caller finds both alike.
func (edits *fileEdits) guardHelpersSource() string {
	if !edits.checksSizes && !edits.checksSteps && !edits.checksCallbacks && !edits.checksLimits && !edits.checksTypes {
		return ""
	}

	const (
		place  = "name: string, location: string"
		growth = "other code changes its size while the loop runs"
		untrue = "the value is not what its type says"
	)

	source := functionKeyword + edits.prefix + grewHelper + "(" + place + ", reason = \"" + growth + "\"): never { " +
		"const violation = new RangeError(\"" + settings.ViolationPrefix +
		"the loop that reads \" + name + \" (\" + location + " +
		"\") was stopped: \" + reason + \", so the loop may never end\"); " +
		"violation.name = \"ContractViolation\"; throw violation; } "

	if edits.checksTypes {
		// Without a value there is nothing to read: the loop reads another one, as in
		// text ?? "", or ends with an error of its own.
		source += functionKeyword + edits.prefix + typedHelper + "(held: any, isText: boolean, " + place + "): any { " +
			"return typeof held === \"string\" || !isText && ArrayBuffer.isView(held) || " +
			"held === undefined || held === null ? held : " +
			edits.prefix + grewHelper + "(name, location, \"" + untrue + "\"); } "
	}

	if edits.checksSizes || edits.checksSteps || edits.checksCallbacks {
		source += functionKeyword + edits.prefix + sizeHelper + "(held: any, " + place + "): number { " +
			"const size: unknown = " + edits.prefix + isArrayHelper +
			"(held) || held.size === undefined ? held.length : held.size; " +
			"return typeof size === \"number\" && size <= " + strconv.Itoa(longestArray) + " ? size : " +
			edits.prefix + grewHelper + "(name, location); } "
	}

	if edits.checksSteps {
		source += functionKeyword + "* " + edits.prefix + stepsHelper +
			"(held: any, read: (held: any) => any, " + place + "): any { " +
			"let rounds = " + edits.prefix + sizeHelper + "(held, name, location); " +
			"for (const element of read(held)) { if (--rounds < 0) { " + edits.prefix + grewHelper +
			"(name, location); } yield element; } } "
	}

	if edits.checksCallbacks {
		source += functionKeyword + edits.prefix + callbackHelper +
			"(held: any, run: (held: any, counted: any) => any, " + place + "): any { " +
			"let rounds = " + edits.prefix + sizeHelper + "(held, name, location); " +
			"return run(held, (callback: any): any => typeof callback !== \"function\" ? callback : " +
			"function (this: any, value: any, key: any, all: any): void { if (--rounds < 0) { " +
			edits.prefix + grewHelper + "(name, location); } callback.call(this, value, key, all); }); } "
	}

	if edits.checksLimits {
		source += functionKeyword + edits.prefix + limitHelper +
			"(value: any, before: any, direction: number, " + place + "): any { if (typeof value !== \"number\" || " +
			"(direction === " + strconv.Itoa(int(neverRises)) + " ? value > before : " +
			"direction === " + strconv.Itoa(int(neverFalls)) + " ? value < before : " +
			"before === undefined ? value > " + strconv.Itoa(longestArray) + " : value !== before)) { " +
			edits.prefix + grewHelper + "(name, location); } return value; } "
	}

	return source
}
