package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The helpers of the checks that keep a loop from being endless. sizeOf gives the
// number of elements of a value, and grew throws. steps reads an iterable and counts,
// callback counts the calls of a function, limit checks a value that a loop reads, and
// typed checks that a value is what its type says. placed checks that a search goes on behind
// its start. elements is steps for a place where
// nothing runs between two elements: it reads all of them and returns a list. counted is
// the generator behind steps. target runs a function with the value that a pattern gets
// from an outer one, mapped counts the elements of each value that a function returns, and
// compared gives a method of a Set the keys of another one.
const (
	sizeHelper     = "_sizeOf"
	grewHelper     = "_grew"
	pairsHelper    = "_pairs"
	stepsHelper    = "_steps"
	callbackHelper = "_callback"
	limitHelper    = "_limit"
	walkHelper     = "_walk"
	typedHelper    = "_typed"
	placedHelper   = "_placed"
	elementsHelper = "_elements"
	countedHelper  = "_counted"
	targetHelper   = "_target"
	mappedHelper   = "_mapped"
	comparedHelper = "_compared"
	// listIterator is the iterator of every array, captured when the module loads.
	listIterator = "_listIterator"
	// iteratorKey and isViewHelper are captured then too.
	iteratorKey  = "_iteratorKey"
	isViewHelper = "_isView"
)

// The names around code of the program: heldName is the value that is read, and
// countingName the function that counts the calls of a callback.
const (
	heldName     = "_held"
	countingName = "_counting"
)

// anyAnnotation is the type of the names in the checks: they hold values whose type may not be
// true.
const anyAnnotation = ": any"

// The parts of the emitted code that several checks share.
const (
	assignment  = " = "
	blockEnd    = " }"
	valueStart  = "(("
	resultStart = "): any { "
	callEnd     = "), "
	// givesHeld is a function that gives the value back that it gets.
	givesHeld = "(held: any): any => held"
)

// longestArray is the largest length of an array, and more than an engine gives a Set or
// a Map
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-properties-of-array-instances).
const longestArray = 1<<32 - 1

// longestBuffer is the largest number of bytes that a buffer may have
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-toindex).
const longestBuffer = 1<<53 - 1

// guardSizes writes the checks of the loops and traversals of a node and of those below
// it: the ones outside first, so that insertClosing closes them last.
func (analyzer *Analyzer) guardSizes(edits *fileEdits, node *shimast.Node) {
	analyzer.guardLoop(edits, node)
	analyzer.guardReading(edits, node)
	analyzer.guardValue(edits, node)

	node.ForEachChild(func(part *shimast.Node) bool {
		analyzer.guardSizes(edits, part)

		return false
	})
}

// guardLoop writes the checks that stand around a loop.
func (analyzer *Analyzer) guardLoop(edits *fileEdits, node *shimast.Node) {
	guards := analyzer.guards

	if guard, isGuarded := guards.rounds[node]; isGuarded {
		analyzer.guardRounds(edits, node, guard)
	}

	if limits := guards.reads[node]; limits != nil {
		analyzer.guardLimits(edits, node, limits)
	}

	if found, isGuarded := guards.pageLoops[node]; isGuarded {
		analyzer.guardPageLoop(edits, node, found)
	}

	if calls := guards.places[node]; calls != nil {
		analyzer.guardPlaces(edits, node, calls)
	}
}

// guardReading writes the checks of what reads the elements of a value.
func (analyzer *Analyzer) guardReading(edits *fileEdits, node *shimast.Node) {
	guards := analyzer.guards

	if patterns := guards.moved[node]; patterns != nil {
		analyzer.movePatterns(edits, node, patterns)
	}

	if guard, isGuarded := guards.steps[node]; isGuarded {
		analyzer.guardSteps(edits, node, guard)
	}
}

// guardValue writes the checks that get a value or a function and give one back.
func (analyzer *Analyzer) guardValue(edits *fileEdits, node *shimast.Node) {
	guards := analyzer.guards

	if held := guards.mapped[node]; held != nil {
		edits.checksMapped = true
		edits.wrapCall(node, mappedHelper, analyzer.guardedName(edits, held))
	}

	if guards.comparisons[node] {
		edits.checksComparisons = true
		edits.wrapCall(node, comparedHelper, analyzer.guardedName(edits, node))
	}

	if guard, isGuarded := guards.types[node]; isGuarded {
		edits.checksTypes = true
		edits.wrapCall(node, typedHelper,
			strconv.Itoa(int(guard))+argumentSeparator+analyzer.guardedName(edits, node))
	}

	if guards.callbacks[node] {
		analyzer.guardCallback(edits, node)
	}
}

// guardedName renders the arguments that name a value and its place in a violation.
func (analyzer *Analyzer) guardedName(edits *fileEdits, held *shimast.Node) string {
	edits.countsPairs = edits.countsPairs || analyzer.hasNoSize(analyzer.checker.GetTypeAtLocation(held))

	return javaScriptString(nodeText(edits.file, held)) + argumentSeparator +
		javaScriptString(analyzer.location(edits.file, held)) + settings.CloseParenthesis
}

// startOf is where the text of a node starts, behind the comments in front of it.
func (edits *fileEdits) startOf(node *shimast.Node) int {
	return skipTrivia(edits.file.Text(), node.Pos())
}

// wrap inserts text around a node.
func (edits *fileEdits) wrap(node *shimast.Node, before, behind string) {
	edits.insert(edits.startOf(node), before)
	edits.closeAt(node, behind)
}

// wrapCall makes a node the first argument of a helper; the others follow it.
func (edits *fileEdits) wrapCall(node *shimast.Node, helper, others string) {
	edits.wrap(node, edits.prefix+helper+settings.OpenParenthesis, argumentSeparator+others)
}

// closeAt inserts the text that closes a check around a node.
func (edits *fileEdits) closeAt(node *shimast.Node, text string) {
	edits.insertClosing(edits.startOf(node), node.End(), text)
}

// wrapLoop declares a variable in front of a loop, also of its labels, in a block of its
// own.
func (edits *fileEdits) wrapLoop(loop *shimast.Node, declaration string) {
	statement := loop
	for statement.Parent.Kind == shimast.KindLabeledStatement {
		statement = statement.Parent
	}

	edits.wrap(statement, "{ let "+declaration+endStatement, blockEnd)
}

// guardSteps gives a reader the elements of a value from something that counts them. A
// pattern of an assignment moves into a function that gets the value; one of a
// declaration is written by movePatterns.
func (analyzer *Analyzer) guardSteps(edits *fileEdits, node *shimast.Node, guard stepGuard) {
	switch {
	case node.Kind == shimast.KindArrayBindingPattern:
	case isArrayPattern(node):
		edits.checksTargets = true
		held := edits.prefix + heldName
		edits.wrap(node, edits.prefix+targetHelper+valueStart+held+anyAnnotation+"): void => { (",
			assignment+analyzer.countedName(edits, held, guard)+"); }).value")
	default:
		// The name of the method that gives the iterator stands behind the value.
		held := edits.prefix + heldName

		view := callEnd + settings.OpenParenthesis + held + anyAnnotation + settings.CloseParenthesis + anyAnnotation +
			" => (" + held
		if guard.held != node {
			view += chainText(guard.held)
		}

		edits.wrap(node, edits.noteSteps(guard)+valueStart, callEnd+analyzer.guardedPlace(edits, guard)+chainText(node))
		edits.closeAt(guard.held, view)
	}
}

// countedName renders the counted elements of a value that has a name.
func (analyzer *Analyzer) countedName(edits *fileEdits, name string, guard stepGuard) string {
	return edits.noteSteps(guard) + settings.OpenParenthesis + name + argumentSeparator + givesHeld +
		argumentSeparator + analyzer.guardedPlace(edits, guard)
}

// noteSteps is the name of the helper that counts the elements of a value.
func (edits *fileEdits) noteSteps(guard stepGuard) string {
	if guard.isCopied {
		edits.copiesSteps = true

		return edits.prefix + elementsHelper
	}

	edits.checksSteps = true

	return edits.prefix + stepsHelper
}

// guardedPlace renders the last arguments of the helpers that count elements.
func (analyzer *Analyzer) guardedPlace(edits *fileEdits, guard stepGuard) string {
	place := strings.TrimSuffix(analyzer.guardedName(edits, guard.held), settings.CloseParenthesis)

	switch {
	case guard.lead > settings.EmptyLength:
		return place + argumentSeparator + cmp.Or(guard.limit, missingValue) + argumentSeparator +
			strconv.Itoa(guard.lead) + settings.CloseParenthesis
	case guard.limit != "":
		return place + argumentSeparator + guard.limit + settings.CloseParenthesis
	default:
		return place + settings.CloseParenthesis
	}
}

// chainText is what keeps an optional chain alive behind a value that gets a check: the
// question mark of its first link ends all of it, and the check cuts it into two.
func chainText(value *shimast.Node) string {
	access := value.Parent
	if !isMemberRead(access) || access.Expression() != value ||
		access.Flags&shimast.NodeFlagsOptionalChain == noFlags || access.QuestionDotToken() != nil {
		return ""
	}

	if access.Kind == shimast.KindElementAccessExpression {
		return "?."
	}

	return "?"
}

// guardRounds counts the rounds of a for...of statement. An array, a Set or a Map that
// gets no element has at most as many rounds as elements at the start.
func (analyzer *Analyzer) guardRounds(edits *fileEdits, loop *shimast.Node, guard stepGuard) {
	held := guard.held
	name := edits.stateName()
	value, rounds := name+"_value", name+"_rounds"

	edits.wrapLoop(loop, value+anyAnnotation+argumentSeparator+rounds+assignment+strconv.Itoa(settings.Zero))

	place := analyzer.guardedName(edits, held)
	size := edits.prefix + sizeHelper + settings.OpenParenthesis + cmp.Or(guard.limit, value) + argumentSeparator +
		place

	if guard.limit == strconv.Itoa(longestArray) {
		size = guard.limit
		edits.checksPlaces = true
	} else {
		edits.checksSizes = true
	}

	if guard.least != settings.Zero {
		least := strconv.Itoa(guard.least)
		size += argumentSeparator + rounds + " < " + least + " && (" + rounds + assignment + least +
			settings.CloseParenthesis
	}

	edits.wrap(held, settings.OpenParenthesis+value+assignment+settings.OpenParenthesis,
		callEnd+rounds+assignment+size+argumentSeparator+value+settings.CloseParenthesis+chainText(held))

	check := "if (--" + rounds + " < 0) { " + edits.prefix + grewHelper + settings.OpenParenthesis + place + "; } "

	body := loop.Statement()
	if body.Kind == shimast.KindBlock {
		edits.insert(edits.startOf(body)+len("{"), settings.Space+check)
	} else {
		edits.wrap(body, "{ "+check, blockEnd)
	}
}

// guardLimits checks the values that a loop reads as its limits. Reads of one value
// share the last value that was read.
func (analyzer *Analyzer) guardLimits(edits *fileEdits, loop *shimast.Node, limits map[*shimast.Node]limitGuard) {
	edits.checksLimits = true

	reads := make([]*shimast.Node, settings.EmptyLength, len(limits))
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
		declaration += names[text] + anyAnnotation + assignment + firstLimit(read, limits[read])
	}

	edits.wrapLoop(loop, declaration)

	for _, read := range reads {
		state := names[nodeText(edits.file, read)]
		analyzer.guardLimit(edits, read, limits[read], state, analyzer.largestLimit(loop, read, limits[read], state))
	}
}

// guardPlaces compares the place that each search in a list gives with its start. A list of another
// program can have a method indexOf of its own.
func (analyzer *Analyzer) guardPlaces(edits *fileEdits, loop *shimast.Node, calls map[*shimast.Node]bool) {
	edits.checksFound = true

	start := edits.stateName()
	edits.wrapLoop(loop, start+anyAnnotation)

	for _, call := range slices.SortedFunc(maps.Keys(calls), func(first, second *shimast.Node) int {
		return cmp.Compare(first.Pos(), second.Pos())
	}) {
		given := strconv.Itoa(settings.Zero)

		if arguments := call.Arguments(); len(arguments) > settings.SecondArgument {
			given = start
			edits.wrap(
				arguments[settings.SecondArgument],
				start+assignment+settings.OpenParenthesis, settings.CloseParenthesis,
			)
		}

		edits.wrapCall(call, placedHelper, given+argumentSeparator+
			analyzer.guardedName(edits, skipOuter(call.Expression()).Expression()))
	}
}

// guardLimit checks one read of a limit, whose last value is in the variable state.
func (analyzer *Analyzer) guardLimit(
	edits *fileEdits, read *shimast.Node, direction limitGuard, state, largest string,
) {
	others := []string{"", largest, strconv.Itoa(int(direction)), analyzer.guardedName(edits, read)}

	before := settings.OpenParenthesis + state + assignment + edits.prefix + limitHelper + settings.OpenParenthesis
	after := strings.Join(others, argumentSeparator) + settings.CloseParenthesis

	if direction == fallsAlways && !isLengthRead(read) && !isSizeRead(read) {
		// The list itself is read: its length is checked, and then the list is given.
		before = settings.OpenParenthesis + before
		after = memberSeparator + lengthProperty + after + argumentSeparator + nodeText(edits.file, read) +
			settings.CloseParenthesis
	}

	if startsStatement(read) {
		// Without a semicolon behind it, the statement in front would call its last value.
		before = ";" + before
	}

	edits.wrap(read, before, after)
}

// startsStatement reports whether the text of an expression begins a statement that stands
// behind other ones.
func startsStatement(expression *shimast.Node) bool {
	start := expression.Pos()
	for around := expression.Parent; around.Pos() == start; around = around.Parent {
		if around.Kind == shimast.KindExpressionStatement {
			return holdsStatements(around.Parent)
		}
	}

	return false
}

// holdsStatements reports whether a node has a list of statements.
func holdsStatements(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindBlock, shimast.KindSourceFile, shimast.KindModuleBlock, shimast.KindCaseClause,
		shimast.KindDefaultClause:
		return true
	default:
		return false
	}
}

// largestLimit is the text of what a read may be at most: the last value, or the length that
// the loop itself gives the list by a write at a number.
func (analyzer *Analyzer) largestLimit(
	loop, read *shimast.Node, direction limitGuard, state string,
) string {
	if direction != neverRises || !isLengthRead(read) {
		return state
	}

	longest := analyzer.growthIn(loop).numberedLength(read.Expression())
	if longest == settings.Zero {
		return state
	}

	limit := strconv.FormatFloat(longest, 'f', settings.EmptyLength, settings.DoubleBits)

	return settings.OpenParenthesis + state + " < " + limit + " ? " + limit + " : " + state + settings.CloseParenthesis
}

// firstLimit is the limit before the first read: the largest length there is, one more than it for a
// length that has to be smaller, or a number that every other one passes.
func firstLimit(read *shimast.Node, direction limitGuard) string {
	switch {
	case direction == staysSame:
		return missingValue
	case direction == fallsAlways:
		return strconv.Itoa(longestArray + nextElement)
	case direction == risesAlways:
		return "-" + strconv.Itoa(nextElement)
	case read.Name().Text() == lengthProperty:
		return strconv.Itoa(longestArray)
	case direction == neverRises:
		return noLimit
	default:
		return "-" + noLimit
	}
}

// guardCallback counts the calls that forEach of a Set or a Map makes.
func (analyzer *Analyzer) guardCallback(edits *fileEdits, call *shimast.Node) {
	edits.checksCallbacks = true

	callback := call.Arguments()[settings.FirstArgument]
	held := skipOuter(call.Expression()).Expression()

	edits.wrap(call, edits.prefix+callbackHelper+valueStart, callEnd+analyzer.guardedName(edits, held))

	value, counting := edits.prefix+heldName, edits.prefix+countingName
	edits.closeAt(held, "), ("+value+anyAnnotation+argumentSeparator+counting+anyAnnotation+"): any => ("+value)
	edits.wrap(callback, counting+settings.OpenParenthesis, settings.CloseParenthesis)
}

// stateName is a new name for the state of a check.
func (edits *fileEdits) stateName() string {
	edits.states++

	return edits.prefix + "_" + strconv.Itoa(edits.states) + "_state"
}
