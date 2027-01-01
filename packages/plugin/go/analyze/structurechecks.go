package analyze

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The helpers of the check that a value has no cycle. walked checks a value. passes notes
// that the next call gets a part of a value that was already checked, passing makes a
// callback that notes this for each of its calls, and taken reads the note and deletes it.
// The last four are what the module captures when it loads.
const (
	walkedHelper     = "_walked"
	passesHelper     = "_passes"
	passingHelper    = "_passing"
	takenHelper      = "_taken"
	passedNote       = "_passed"
	descriptorHelper = "_descriptorOf"
	keysHelper       = "_keysOf"
	prototypeHelper  = "_prototypeOf"
)

// structureChecks are the obligations that a function checks when it starts.
type structureChecks struct {
	function    *shimast.Node
	obligations []*structureObligation
	// takesNote says that a call of the function can come with a checked value.
	takesNote bool
}

// writeChecks writes the checks of all functions and loops that walk a structure.
func (found *structures) writeChecks(changes []*fileEdits) {
	byFile := map[*shimast.SourceFile]*fileEdits{}
	for _, edits := range changes {
		byFile[edits.file] = edits
	}

	checks := found.entryChecks()

	// The order of a Go map differs from run to run, and the emitted code may not.
	for _, part := range found.proven {
		found.writeNotes(byFile, part, checks)
	}

	found.writeTurns(byFile)
	found.writePageWalks(byFile)

	for _, function := range found.inOrder(slices.Collect(maps.Keys(checks))) {
		found.writeEntry(byFile[sourceFileOf(function)], checks[function])
	}

	for _, loop := range found.inOrder(slices.Collect(maps.Keys(found.loops))) {
		walked := found.loops[loop]

		switch {
		case walked.visited != nil:
			found.writeVisitedCheck(byFile[sourceFileOf(loop)], loop, walked.visited)
		case walked.isEnded:
			found.writeLoopCheck(byFile[sourceFileOf(loop)], loop, walked)
		default:
		}
	}
}

// inOrder sorts places by their order in the program.
func (found *structures) inOrder(places []*shimast.Node) []*shimast.Node {
	slices.SortFunc(places, found.analyzer.recursion.graph.order)

	return places
}

// entryChecks are the obligations by function, for the functions that code outside of the
// program can call.
func (found *structures) entryChecks() map[*shimast.Node]*structureChecks {
	checks := map[*shimast.Node]*structureChecks{}

	for _, obligation := range found.asked {
		function := obligation.parameter.Parent
		if !found.isVisible(function) {
			continue
		}

		if checks[function] == nil {
			checks[function] = &structureChecks{function: function, obligations: nil, takesNote: false}
		}

		checks[function].obligations = append(checks[function].obligations, obligation)
	}

	return checks
}

// isVisible reports whether something else than the calls that the program shows can run a
// function.
func (found *structures) isVisible(function *shimast.Node) bool {
	if found.leaksInnerName(function) {
		return true
	}

	if isFunctionExpression(function) {
		if given := found.callbackCall(withOuter(function).Parent); given != nil {
			return skipOuter(given.callback) != function
		}
	}

	symbol := found.analyzer.onlyNameOf(function)

	return symbol == nil || !found.isOnlyCalled(symbol)
}

// leaksInnerName reports whether a function expression gives itself away under the name that
// only its own body knows.
func (found *structures) leaksInnerName(function *shimast.Node) bool {
	return function.Kind == shimast.KindFunctionExpression && function.Name() != nil &&
		!found.isOnlyCalled(function.Symbol())
}

// isOnlyCalled reports whether every mention of a function calls it, or gives it to a method
// of an array.
func (found *structures) isOnlyCalled(symbol *shimast.Symbol) bool {
	return found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		return declaresOrImports(mention) || found.isPlainUse(mention)
	})
}

// onlyNameOf is the only name that a function has when its module does not export it, or nil.
func (analyzer *Analyzer) onlyNameOf(function *shimast.Node) *shimast.Symbol {
	declaration := function
	if isFunctionExpression(function) {
		declaration = withOuter(function).Parent
		if declaration.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(declaration) {
			return nil
		}
	} else if function.Kind != shimast.KindFunctionDeclaration {
		return nil
	}

	if analyzer.isVisibleOutside(declaration) {
		return nil
	}

	return declaration.Symbol()
}

// isPlainUse reports whether a mention of a function calls it, or gives it to a method of
// an array.
func (found *structures) isPlainUse(mention *shimast.Node) bool {
	if call := callOf(mention); call != nil {
		return call.Kind == shimast.KindCallExpression && len(found.edges.runsAt(call)) > settings.EmptyLength
	}

	given := found.callbackCall(withOuter(mention).Parent)

	return given != nil && skipOuter(given.callback) == mention
}

// writeEntry writes the check of a function in front of all others: those that follow the
// type go down along every cycle.
func (found *structures) writeEntry(edits *fileEdits, check *structureChecks) {
	text := strings.Join(found.checkBeforeDefaults(edits, check), argumentSeparator)
	if check.takesNote {
		text = edits.prefix + takenHelper + "() || (" + text + settings.CloseParenthesis
	}

	body := check.function.Body()
	if body.Kind != shimast.KindBlock {
		edits.insertFirst(edits.startOf(body), "(("+text+callEnd+settings.OpenParenthesis)
		edits.closeAt(body, "))")
		// Only the function around the patterns of the parameters closes behind this check.
		edits.edits[len(edits.edits)-singleMember].sequence = math.MaxInt - singleMember

		return
	}

	edits.insertFirst(entryPosition(check.function), entryStatements(check.function, text))
}

// checkBeforeDefaults renders the checks of a function, and lets each one also run before the default
// values behind its parameter: these run before the body
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-functiondeclarationinstantiation),
// so total(node, sum = walk(node)) walks the value there. The body checks it again, because a default value
// runs only when its argument is missing, and it can change the value.
func (found *structures) checkBeforeDefaults(edits *fileEdits, check *structureChecks) []string {
	var calls []string

	ofNames := map[*shimast.Node]string{}

	for _, obligation := range check.obligations {
		for _, name := range namesBound(obligation.parameter.Name()) {
			call := found.walkedCall(edits, obligation.names, walkedPlace{
				value: name.Text(),
				path:  functionName(check.function) + " parameter " + nodeText(edits.file, name),
				node:  obligation.parameter,
			})
			calls = append(calls, call)

			if before, found := ofNames[name]; found {
				call = before + argumentSeparator + call
			}

			ofNames[name] = call
		}
	}

	walk := &entryWalk{edits: edits, ofNames: ofNames, checks: nil, isOutermost: true}
	for _, parameter := range check.function.Parameters() {
		walk.bind(parameter)
	}

	return calls
}

// namesBound are the variables of a declaration. The body of a function reaches an object that a
// pattern takes apart only through them.
func namesBound(name *shimast.Node) []*shimast.Node {
	if name.Kind == shimast.KindIdentifier {
		return []*shimast.Node{name}
	}

	var names []*shimast.Node

	for _, element := range name.AsBindingPattern().Elements.Nodes {
		if element.Name() != nil {
			names = append(names, namesBound(element.Name())...)
		}
	}

	return names
}

// walkedPlace names a checked value and the place in a violation.
type walkedPlace struct {
	node        *shimast.Node
	value, path string
}

// walkedCall renders the call that checks a value.
func (found *structures) walkedCall(edits *fileEdits, names []string, place walkedPlace) string {
	edits.checksCycles = true
	edits.checksArrays = true

	return edits.prefix + walkedHelper + settings.OpenParenthesis + place.value + argumentSeparator +
		namesText(names) + argumentSeparator + javaScriptString(place.path) + argumentSeparator +
		javaScriptString(found.analyzer.location(edits.file, place.node)) + settings.CloseParenthesis
}

func namesText(names []string) string {
	quoted := make([]string, settings.EmptyLength, len(names))
	for _, name := range names {
		quoted = append(quoted, javaScriptString(name))
	}

	return "[" + strings.Join(quoted, argumentSeparator) + "]"
}

// writeLoopCheck counts the rounds of a loop. A variable goes down one way, which has no
// more objects than can be checked. A list visits every way to an object, so the emitted code
// counts the ways in front of the loop. An element that is no object has no way: its round gives
// nothing further, so the list is empty after as many of these rounds in turn as it has elements.
func (found *structures) writeLoopCheck(edits *fileEdits, loop *shimast.Node, walked loopStructure) {
	name, rounds := walked.value.Text(), edits.stateName()
	edits.countsWalks = true

	if walked.repeats == settings.EmptyLength {
		edits.wrapLoop(loop, rounds+assignment+strconv.Itoa(settings.StructureSizeLimit))
	} else {
		found.countWays(edits, loop, walked, rounds)
	}

	round := found.roundOf(edits, loop, walked, rounds)
	check := round.condition + " < 0" + found.outgrown(loop, walked, rounds) + ") { " +
		edits.prefix + grewHelper + settings.OpenParenthesis +
		javaScriptString(name) + argumentSeparator + javaScriptString(found.analyzer.location(edits.file, loop)) +
		argumentSeparator + "\"the walk goes on for longer than the value was large\"); } "

	if body := loop.Statement(); body.Kind == shimast.KindBlock {
		edits.insert(round.place, check)
	} else {
		edits.wrap(body, "{"+check, blockEnd)
	}
}

// countedRound says where a round of a loop is counted, and what counts it. The loop goes on for too long
// when the count is below zero.
type countedRound struct {
	condition string
	place     int
}

// roundOf counts a round behind the place that takes its element.
func (found *structures) roundOf(
	edits *fileEdits, loop *shimast.Node, walked loopStructure, rounds string,
) countedRound {
	body := loop.Statement()
	start := edits.startOf(body) + len("{")

	every := " if (--" + rounds

	if walked.taken == nil {
		return countedRound{condition: every, place: start}
	}

	name := walked.taken.variable.Name()
	if walked.taken.place == nil && body.Locals() != nil && body.Locals().Get(name) != nil {
		return countedRound{condition: every, place: start}
	}

	others := rounds + othersState
	condition := " if (((typeof " + name + " === \"object\" && " + name + " !== null) || typeof " + name +
		" === \"function\" ? (" + others + assignment + notReset + ", --" + rounds + ") : (" + others + assignment +
		others + " < 0 ? " + found.roundsLeft(loop, walked.value) + " + " +
		strconv.Itoa(found.addedRounds(loop)+nextElement) + " : " + others + " - 1))"

	if walked.taken.place != nil {
		return countedRound{condition: ";" + condition, place: walked.taken.place.End()}
	}

	return countedRound{condition: condition, place: start}
}

// othersState ends the name of the count of the rounds in turn whose elements are no objects.
const othersState = "_others"

// countWays counts the ways to the parts of a list when the loop starts.
func (found *structures) countWays(edits *fileEdits, loop *shimast.Node, walked loopStructure, rounds string) {
	name := walked.value.Text()
	call := strings.TrimSuffix(
		found.walkedCall(edits, walked.names, walkedPlace{value: name, path: name, node: loop}),
		settings.CloseParenthesis,
	) + argumentSeparator + strconv.Itoa(walked.repeats) + argumentSeparator +
		"(ways: number): void => { " + found.mostOf(loop, walked, rounds) + rounds + assignment +
		waysWith(found.addedRounds(loop)) + "; })"
	declaration := found.analyzer.valueSymbol(walked.value).ValueDeclaration()
	start := declaration.Initializer()

	states := rounds + othersState + assignment + notReset + argumentSeparator + rounds + assignment +
		strconv.Itoa(settings.Zero)
	if found.countsLength(loop, walked) {
		states += argumentSeparator + rounds + mostState + assignment + strconv.Itoa(settings.Zero)
	}

	if start == nil || !isInside(declaration, loop) {
		edits.wrapLoop(loop, states+endStatement+call)

		return
	}

	edits.wrapLoop(loop, states)

	before := edits.prefix + walkedHelper + settings.OpenParenthesis
	edits.wrap(start, before, strings.TrimPrefix(call, before+name))
}

// addedRounds is the number of rounds that a loop may have beyond what its value gives at the start: a
// function that code outside of the program gives can add some elements or parts.
func (found *structures) addedRounds(loop *shimast.Node) int {
	if found.analyzer.growthWithoutGiven(loop).callsGiven {
		return settings.AddedRoundsLimit
	}

	return settings.Zero
}

// mostState ends the name of the largest length that a walked list may have.
const mostState = "_most"

// countsLength reports whether the emitted code looks at the length of a walked list in every round. A
// function from outside can make each round put more elements into it than the one before, so the memory
// would be full before the rounds are used up.
func (found *structures) countsLength(loop *shimast.Node, walked loopStructure) bool {
	return found.addedRounds(loop) != settings.Zero && walked.repeats != settings.EmptyLength &&
		found.roundsLeft(loop, walked.value) == walked.value.Text()+"."+lengthProperty
}

// mostOf sets the largest length: every element is a way to a part, or one that other code adds.
func (found *structures) mostOf(loop *shimast.Node, walked loopStructure, rounds string) string {
	if !found.countsLength(loop, walked) {
		return ""
	}

	return rounds + mostState + " = ways + " + strconv.Itoa(settings.AddedRoundsLimit) + "; "
}

// outgrown is the condition that a walked list has more elements than it may have.
func (found *structures) outgrown(loop *shimast.Node, walked loopStructure, rounds string) string {
	if !found.countsLength(loop, walked) {
		return ""
	}

	return " || " + found.roundsLeft(loop, walked.value) + " > " + rounds + mostState
}

// waysWith is the number of ways with the rounds that other code may add. A larger count could not go
// down one by one.
func waysWith(added int) string {
	if added == settings.Zero {
		return "ways"
	}

	return "ways > " + strconv.Itoa(largestCount-added) + " ? ways : ways + " + strconv.Itoa(added)
}

// writeNotes writes at the calls of a recursion that they give a part of a checked value,
// so that no level of it checks the same objects again.
func (found *structures) writeNotes(
	byFile map[*shimast.SourceFile]*fileEdits,
	part *recursivePart,
	checks map[*shimast.Node]*structureChecks,
) {
	covered := &coverage{found: found, checks: checks, seen: map[*shimast.Node]bool{}}

	for _, run := range found.runsOf(part) {
		check := checks[bodyOwner(run.code)]
		if check == nil || sourceFileOf(run.site) != sourceFileOf(run.code) || !startsWithBody(check.function) ||
			!covered.givesParts(run, check.obligations) || len(found.edges.runsAt(run.site)) != singleMember {
			continue
		}

		if found.noteCall(byFile[sourceFileOf(run.site)], run) {
			check.takesNote = true
		}
	}
}

// bodyOwner is the function with the body that a code runs, or nil.
func bodyOwner(code *shimast.Node) *shimast.Node {
	if isClass(code) {
		return constructorOf(code)
	}

	return code
}

// startsWithBody reports whether no code runs between a call and the check in the body. The
// values of fields and the constructor of a base class run in front of it, and the body of a
// generator waits for the first element.
func startsWithBody(function *shimast.Node) bool {
	if isGenerator(function) {
		return false
	}

	if class := function.Parent; function.Kind == shimast.KindConstructor &&
		(extendedBy(class) != nil || hasFieldValues(class) || hasDecorator(class)) {
		return false
	}

	return !slices.ContainsFunc(function.Parameters(), func(parameter *shimast.Node) bool {
		return parameter.Name().Kind != shimast.KindIdentifier || parameter.Initializer() != nil
	})
}

// noteCall wraps the last argument of a call, which is the last code that runs in front of
// the function, or the callback of a method.
func (found *structures) noteCall(edits *fileEdits, run graphRun) bool {
	if run.site.Kind == shimast.KindTaggedTemplateExpression {
		return false
	}

	arguments := run.site.Arguments()
	if len(arguments) == settings.EmptyLength {
		return false
	}

	last, helper := arguments[len(arguments)-singleArgument], passesHelper
	if given := found.callbackCall(run.site); !run.direct && given != nil {
		last, helper = given.callback, passingHelper
	}

	if isSpread(last) {
		return false
	}

	edits.notesParts = true
	edits.wrap(last, edits.prefix+helper+settings.OpenParenthesis, settings.CloseParenthesis)

	return true
}

// coverage decides which calls give only parts of values that a function has checked.
type coverage struct {
	found  *structures
	checks map[*shimast.Node]*structureChecks
	seen   map[*shimast.Node]bool
}

func (covered *coverage) givesParts(run graphRun, obligations []*structureObligation) bool {
	return !slices.ContainsFunc(obligations, func(obligation *structureObligation) bool {
		arc := covered.found.arcInto(run, obligation.parameter)

		return arc == nil || !covered.isChecked(arc.from, obligation.names) ||
			slices.ContainsFunc(arc.names, func(name string) bool { return !slices.Contains(obligation.names, name) })
	})
}

// isChecked reports whether the value of a parameter was checked over some fields: when its
// function started, or, for a callback, in the function around it.
func (covered *coverage) isChecked(parameter *shimast.Node, names []string) bool {
	if check := covered.checks[parameter.Parent]; check != nil {
		return slices.ContainsFunc(check.obligations, func(obligation *structureObligation) bool {
			return obligation.parameter == parameter && slices.Equal(obligation.names, names)
		})
	}

	if !isFunctionExpression(parameter.Parent) || covered.seen[parameter] {
		return covered.seen[parameter]
	}

	covered.seen[parameter] = true

	callers := covered.found.edges.callersOf(parameter.Parent)
	isCovered := len(callers) > settings.EmptyLength && !slices.ContainsFunc(callers, func(run graphRun) bool {
		return !covered.givesParts(run, []*structureObligation{{
			parameter: parameter, names: names, isCounted: false,
		}})
	})
	covered.seen[parameter] = isCovered

	return isCovered
}

// insertFirst inserts text in front of every other text at a position.
func (edits *fileEdits) insertFirst(position int, text string) {
	edits.insert(position, text)
	edits.edits[len(edits.edits)-singleMember].start = -singleMember
}

// closeLast closes a check around a node behind every other one that starts and ends with
// the node.
func (edits *fileEdits) closeLast(node *shimast.Node, text string) {
	edits.closeAt(node, text)
	edits.edits[len(edits.edits)-singleMember].sequence = math.MaxInt
}

// cycleHelpersSource generates the helpers of the check that a value has no cycle.
func (edits *fileEdits) cycleHelpersSource() string {
	if !edits.checksCycles {
		return ""
	}

	source := edits.walkedSource()
	if !edits.notesParts {
		return source
	}

	note := edits.prefix + passedNote

	return source + functionKeyword + edits.prefix + takenHelper + "(): boolean { const passed = " + note + "; " +
		note + " = false; return passed; } " +
		functionKeyword + edits.prefix + passesHelper + "(held: any): any { " + note + " = true; return held; } " +
		functionKeyword + edits.prefix + passingHelper + "(callback: any): any { return function (this: any, " +
		"...given: any[]): any { " + note + " = true; return callback.apply(this, given); }; } "
}

// cycleCaptures declare what the helpers need when the module loads.
func (edits *fileEdits) cycleCaptures() string {
	captures := edits.capture(descriptorHelper, anyType, globalObject+"Object.getOwnPropertyDescriptor") +
		edits.capture(prototypeHelper, anyType, globalObject+"Object.getPrototypeOf") +
		edits.capture(keysHelper, anyType, globalObject+"Object.keys")

	if !edits.visits {
		captures += edits.capture(newMapHelper, anyType, globalObject+"Map")
	}

	if edits.notesParts {
		captures += "var " + edits.prefix + passedNote + " = false; "
	}

	return captures
}

// largestCount is the largest number that a loop can count down one by one: 2 ** 53 - 1 is the
// last integer with a neighbour of its own on both sides
// (https://tc39.es/ecma262/multipage/numbers-and-dates.html#sec-number.max_safe_integer).
const largestCount = 1<<53 - 1

// walkedSource is the helper that looks for a cycle. It goes down with a list of its own
// and not with calls, so a deep value does not fill the stack. It visits every object once,
// however many others hold it, and an object that it finds again below itself closes a
// cycle: its number of ways is still 0. repeats is how often a walk takes each way. It reads
// descriptors: an accessor is never called. A Proxy can give new objects and new elements
// without an end, so the numbers of objects and of parts have a limit. So has the number of
// ways that tell gets: above the largest safe integer a loop could not count it down. The name
// "*" stands for every field that Object.keys gives, without the elements of a list.
func (edits *fileEdits) walkedSource() string {
	limit := strconv.Itoa(settings.StructureSizeLimit)

	return functionKeyword + edits.prefix + walkedHelper +
		"(value: any, names: readonly string[], path: string, location: string, " +
		"repeats = 1, tell?: (ways: number) => void): any { " +
		"const isObject = (held: any): boolean => " +
		"(typeof held === \"object\" && held !== null) || typeof held === \"function\"; " +
		"if (!isObject(value)) { tell?.(1); return value; } let parts = 0; " +
		"const seen: any = new (" + edits.prefix + newMapHelper + "())([[value, 0]]), " +
		"nodes: any[] = [value], next: number[] = [0], " +
		"sizes: number[] = [], ways: number[] = [1], fields: (readonly string[])[] = []; " +
		"const stop = (reason: string): never => { let place = path; " +
		"for (let level = 0; level < nodes.length; level++) { " +
		"if (level === " + strconv.Itoa(settings.StructurePathLimit) + ") { place += \"...\"; break; } " +
		"const part = next[level]! - 1; " +
		"if (part >= 0) { place += part < sizes[level]! ? \"[\" + part + \"]\" : " +
		"\".\" + fields[level]![part - sizes[level]!]; } } " +
		"const violation = new " + globalObject + rangeErrorTypeName + "(\"" + settings.ViolationPrefix +
		"contract value without a cycle violated at \" + " +
		"place + \" (\" + location + \"): got \" + reason); " +
		"violation.name = \"ContractViolation\"; throw violation; }; " +
		"const read = (node: any, name: string | number): any => { let steps = 0; " +
		"for (let holder = node; holder !== null; holder = " + edits.prefix + prototypeHelper + "()(holder)) { " +
		"const found = " + edits.prefix + descriptorHelper + "()(holder, name); " +
		"if (found !== " + edits.missing() + ") { if (!(\"value\" in found)) { " +
		"stop(\"an accessor, which can give a new value at every read\"); } return found.value; } " +
		"if (++steps > " + limit + ") { stop(\"more prototypes than can be checked\"); } } " +
		"return " + edits.missing() + "; }; " +
		"const sizeOf = (node: any): number => " + edits.prefix + isArrayHelper + "()(node) ? node.length : 0; " +
		"const has = (name: string): boolean => { " +
		"for (let index = 0; index < names.length; index++) { if (names[index] === name) { return true; } } " +
		"return false; }, every = has(\"" + everyField + "\"); " +
		"const fieldsOf = (node: any): readonly string[] => { if (!every) { return names; } " +
		"const own: string[] = [], keys = " + edits.prefix + keysHelper + "()(node), size = sizeOf(node); " +
		"for (let index = 0; index < names.length; index++) { own[index] = names[index]!; } " +
		"for (let index = 0; index < keys.length; index++) { const name = keys[index]!, place = +name; " +
		"if (!has(name) && !(place >= 0 && place < size && place % 1 === 0 && \"\" + place === name)) { " +
		"own[own.length] = name; } } return own; }; " +
		"sizes.push(sizeOf(value)); fields.push(fieldsOf(value)); " +
		"while (true) { const level = nodes.length - 1, node = nodes[level], part = next[level]!, " +
		"size = sizes[level]!, own = fields[level]!; " +
		"if (part === size + own.length) { const total = ways[level]!; seen.set(node, total); " +
		"nodes.pop(); next.pop(); sizes.pop(); ways.pop(); fields.pop(); " +
		"if (level === 0) { if (tell && total > " + strconv.Itoa(largestCount) + ") { " +
		"stop(\"more ways to its parts than can be counted\"); } tell?.(total); return value; } " +
		"ways[level - 1] = ways[level - 1]! + repeats * total; continue; } " +
		"if (++parts > " + limit + ") { stop(\"more parts than can be checked\"); } " +
		"next[level] = part + 1; const held = read(node, part < size ? part : own[part - size]!); " +
		"if (!isObject(held)) { ways[level] = ways[level]! + repeats; continue; } const known = seen.get(held); " +
		"if (known === 0) { stop(\"an object that contains itself\"); } " +
		"if (known !== " + edits.missing() + ") { ways[level] = ways[level]! + repeats * known; continue; } " +
		"if (seen.size >= " + limit + ") { stop(\"more objects than can be checked\"); } " +
		"seen.set(held, 0); nodes.push(held); next.push(0); sizes.push(sizeOf(held)); ways.push(1); " +
		"fields.push(fieldsOf(held)); } } "
}
