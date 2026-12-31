package analyze

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// editRank orders the edits at one position.
type editRank int

const (
	closesCheck editRank = iota
	insertsText
)

// edit inserts text at position. Of two edits at the same position, the text of
// the one with the smaller sequence stands first.
type edit struct {
	// moved is a node whose rendered text follows the text, and behind stands behind it.
	moved *shimast.Node
	// replaced is the node in whose place the text stands.
	replaced *shimast.Node
	text     string
	behind   string
	// rank is closesCheck when the text closes a check, which was opened at start. The start
	// is kept as a negative number, so that the check that was opened last closes first.
	rank     editRank
	start    int
	position int
	sequence int
}

// fileEdits collects the runtime checks for one source file.
type fileEdits struct {
	analyzer *Analyzer
	file     *shimast.SourceFile
	helpers  map[string]*shape
	names    map[*shape]string
	// lastNumbers are the numbers of the last names with each base (uniqueName).
	lastNumbers map[string]int
	// recursions tell which shapes are recursive.
	recursions map[*shape]recursion
	// classes are the classes of the standard library the helpers check.
	classes map[string]bool
	prefix  string
	edits   []edit
	// checksArrays is set when a helper checks an array or a tuple, which
	// needs the captured Array.isArray.
	checksArrays bool
	// readsOwn is set when a helper asks whether an object holds a value itself, which
	// needs the captured Object.prototype.hasOwnProperty.
	readsOwn bool
	// checksResolved is set when a function returns a Promise whose resolved
	// value is checked, which needs the checkResolved helper.
	checksResolved bool
	// checksPatterns is set when a helper checks a template literal type.
	checksPatterns bool
	// checksCase is set when one of them has a place such as Uppercase<string>.
	checksCase bool
	// visits is set when a helper checks a recursive type.
	visits bool
	// checksSizes, checksSteps, checksCallbacks, checksLimits, checksTypes and
	// checksFound are set for the checks that keep a loop from being endless, each of which needs helpers of
	// its own.
	checksSizes     bool
	checksSteps     bool
	checksCallbacks bool
	checksLimits    bool
	// checksMost is set for a length to which other code may add some elements.
	checksMost  bool
	checksTypes bool
	checksFound bool
	// checksPlaces is set for a loop whose rounds a written number limits. The others are
	// set for the checks of the iterators that a spread, a pattern or a method of the
	// library reads.
	checksPlaces      bool
	copiesSteps       bool
	checksTargets     bool
	checksMapped      bool
	checksComparisons bool
	// checksWalks is set for a loop that walks along the nodes of a page.
	checksWalks bool
	// countsPairs says that a check asks for the size of a list of names and values, which has none.
	countsPairs bool
	// checksCycles is set for the check that a value has no cycle, and notesParts when a
	// call can say that it gives a part of a checked value.
	checksCycles bool
	notesParts   bool
	// countsLevels is set when a recursion along the nodes of a page is counted.
	countsLevels bool
	// countsTurns is set when the calls that a page makes before its next task are counted.
	countsTurns bool
	// countsWalks is set when a loop counts the objects that it walks.
	countsWalks bool
	// states is the number of variables that these checks declare.
	states int
}

func newFileEdits(analyzer *Analyzer, file *shimast.SourceFile) *fileEdits {
	return &fileEdits{
		analyzer:    analyzer,
		file:        file,
		prefix:      generatedPrefix(analyzer.namingText(file)),
		helpers:     map[string]*shape{},
		names:       map[*shape]string{},
		lastNumbers: map[string]int{},
		recursions:  map[*shape]recursion{},
		classes:     map[string]bool{},
		edits:       nil,

		checksArrays:      false,
		readsOwn:          false,
		checksResolved:    false,
		checksPatterns:    false,
		checksCase:        false,
		visits:            false,
		checksSizes:       false,
		checksSteps:       false,
		checksCallbacks:   false,
		checksLimits:      false,
		checksMost:        false,
		checksTypes:       false,
		checksFound:       false,
		checksPlaces:      false,
		copiesSteps:       false,
		countsPairs:       false,
		checksWalks:       false,
		checksTargets:     false,
		checksMapped:      false,
		checksComparisons: false,
		checksCycles:      false,
		notesParts:        false,
		countsLevels:      false,
		countsTurns:       false,
		countsWalks:       false,
		states:            settings.EmptyLength,
	}
}

func (edits *fileEdits) insert(position int, text string) {
	edits.edits = append(edits.edits, edit{
		position: position, text: edits.apart(position, text), moved: nil, behind: "", replaced: nil, rank: insertsText,
		start: settings.EmptyLength, sequence: len(edits.edits),
	})
}

// insertClosing inserts the text that closes a check, which was opened at start. Two
// checked expressions that end at the same position lie one inside the other: the one
// that starts later is the inner one, which has to be closed first. When both start at
// the same position too, visit has reached the outer one first.
func (edits *fileEdits) insertClosing(start, position int, text string) {
	edits.edits = append(edits.edits, edit{
		position: position, text: text, moved: nil, behind: "", replaced: nil, rank: closesCheck, start: -start,
		sequence: -len(edits.edits),
	})
}

// replace puts a name in the place of a node, whose text then stands somewhere else.
func (edits *fileEdits) replace(node *shimast.Node, name string) {
	position := edits.startOf(node)
	edits.edits = append(edits.edits, edit{
		position: position, text: edits.apart(position, name) + settings.Space, moved: nil, behind: "", replaced: node,
		rank: insertsText, start: settings.EmptyLength, sequence: math.MaxInt,
	})
}

// insertMoved inserts the text of a node, with the checks in it, between two texts.
func (edits *fileEdits) insertMoved(position int, before string, moved *shimast.Node, behind string) {
	edits.edits = append(edits.edits, edit{
		position: position, text: before, moved: moved, behind: behind, replaced: nil, rank: insertsText,
		start: settings.EmptyLength, sequence: len(edits.edits),
	})
}

// javaScriptString renders text as a JavaScript string literal. TypeScript keeps
// a lone surrogate in three bytes that are not valid UTF-8, which encoding/json
// would replace with U+FFFD, so its escape is written here. In a source text
// these bytes come only from an escape: checkEncodings rejects them as raw bytes.
func javaScriptString(text string) string {
	var builder strings.Builder

	var written int

	builder.WriteString(settings.QuotationMark)

	for position, character := range text {
		if character != utf8.RuneError {
			continue
		}

		surrogate, size := shimstringutil.DecodeJSStringRune(text[position:])
		if shimstringutil.IsSurrogate(surrogate) {
			builder.WriteString(jsonEscaped(text[written:position]))
			fmt.Fprintf(&builder, `\u%04x`, surrogate)

			written = position + size
		}
	}

	builder.WriteString(jsonEscaped(text[written:]))
	builder.WriteString(settings.QuotationMark)

	return builder.String()
}

// jsonEscaped is the JSON escaping of text, which also escapes U+2028 and
// U+2029, without the quotation marks around it.
func jsonEscaped(text string) string {
	var builder strings.Builder

	encoder := json.NewEncoder(&builder)
	encoder.SetEscapeHTML(false)

	encodeError := encoder.Encode(text)
	if encodeError != nil {
		// A string always encodes, and a strings.Builder never fails to write.
		panic(encodeError)
	}

	quoted := strings.TrimSuffix(builder.String(), newline)

	return strings.TrimSuffix(strings.TrimPrefix(quoted, settings.QuotationMark), settings.QuotationMark)
}

// checkCall renders a call of the generated check of a shape for the value
// expression text, or "" when the shape asks for no check.
func (edits *fileEdits) checkCall(current *shape, text, path, location string) string {
	name := edits.checkerName(current)
	if name == "" {
		return ""
	}

	return edits.prefix + checkHelper + settings.OpenParenthesis + text + argumentSeparator + edits.prefix + name +
		argumentSeparator + javaScriptString(path) + argumentSeparator + javaScriptString(location) +
		settings.CloseParenthesis
}

// instrument adds entry checks for every parameter and exit checks for every
// return whose declared type asks for a check: a library contract, a bare
// number, string or boolean, or a structure (object, array, union, Map, Set,
// class) whose parts ask for checks. For Promise<Type> the exit check is on
// the value the returned promise resolves to (exitHelper). All insertions
// stay on their original line, so emitted line numbers are unchanged.
func (analyzer *Analyzer) instrument(edits *fileEdits, functionNode *shimast.Node, returns returnTypeContracts) {
	body := functionNode.Body()
	if body == nil {
		return
	}

	name := functionName(functionNode)
	entry := analyzer.entryChecks(edits, functionNode, name)

	if body.Kind == shimast.KindBlock {
		analyzer.instrumentBlock(edits, functionNode, entry, returns, name)

		return
	}

	analyzer.instrumentExpressionBody(edits, body, entry, returns, name)
}

// exitHelper is the helper that checks a returned value: check for a value,
// checkResolved for a promise, whose resolved value it checks.
func (edits *fileEdits) exitHelper(returns returnTypeContracts) string {
	if returns.resolves {
		edits.checksResolved = true

		return edits.prefix + resolvedHelper
	}

	return edits.prefix + checkHelper
}

// entryChecks renders the check of every parameter whose declared type has
// a condition.
func (analyzer *Analyzer) entryChecks(edits *fileEdits, functionNode *shimast.Node, name string) []string {
	var entry []string

	for _, parameter := range functionNode.Parameters() {
		if isPattern(parameter.Name()) && parameter.Type() != nil {
			entry = append(entry, analyzer.patternChecks(edits, parameter, name)...)

			continue
		}

		if call, checked := analyzer.entryCheck(edits, parameter, name); checked {
			entry = append(entry, call)
		}
	}

	return entry
}

// entryCheck renders the check of a parameter whose declared type has a
// condition, or reports false.
func (analyzer *Analyzer) entryCheck(edits *fileEdits, parameter *shimast.Node, name string) (string, bool) {
	parameterDeclaration := parameter.AsParameterDeclaration()
	if parameterDeclaration.Type == nil || parameter.Name() == nil ||
		parameter.Name().Kind != shimast.KindIdentifier || analyzer.isUnusedReceiver(parameter) {
		return "", false
	}

	parameterShape := analyzer.shapeOf(parameterDeclaration.Type)
	if parameterShape.kind == shapeScalar && parameterShape.contract.DefinitionError != nil {
		return "", false
	}

	parameterName := parameter.Name().Text()

	call := edits.checkCall(
		parameterShape,
		parameterName,
		name+" parameter "+parameterName,
		analyzer.location(edits.file, parameter),
	)
	if call == "" {
		return "", false
	}

	if parameterDeclaration.QuestionToken != nil {
		return settings.OpenParenthesis + parameterName + " === " + missingValue + orElse + call +
			settings.CloseParenthesis, true
	}

	return call, true
}

// isUnusedReceiver reports whether a parameter is this: void, also through an alias. It says that the
// function does not use this, and any object can be there.
func (analyzer *Analyzer) isUnusedReceiver(parameter *shimast.Node) bool {
	return isThisParameter(parameter) && analyzer.shapeOf(parameter.Type()).void
}

// instrumentBlock inserts the entry checks at the start of a function and wraps
// every return.
func (analyzer *Analyzer) instrumentBlock(
	edits *fileEdits,
	functionNode *shimast.Node,
	entry []string,
	returns returnTypeContracts,
	name string,
) {
	body := functionNode.Body()

	if len(entry) > settings.EmptyLength {
		edits.insert(entryPosition(functionNode), entryStatements(functionNode, strings.Join(entry, endStatement)))
	}

	analyzer.wrapReturns(edits, body, returns, name)
}

// entryPosition is the place in the body of a function where the checks of its parameters
// run: behind the statement that stays in front of them.
func entryPosition(function *shimast.Node) int {
	body := function.Body()
	start := skipTrivia(sourceFileOf(function).Text(), body.Pos())

	if body.Kind != shimast.KindBlock {
		return start
	}

	if first := statementBeforeChecks(function); first != nil {
		return first.End()
	}

	return start + len("{")
}

// entryStatements is the text of statements at entryPosition. The semicolon in front ends a
// statement that is written without one.
func entryStatements(function *shimast.Node, statements string) string {
	if statementBeforeChecks(function) == nil {
		return settings.Space + statements + ";"
	}

	return endStatement + statements + ";"
}

// instrumentExpressionBody wraps the body of an expression-bodied arrow
// function in a comma expression that runs the entry checks first.
func (analyzer *Analyzer) instrumentExpressionBody(
	edits *fileEdits,
	body *shimast.Node,
	entry []string,
	returns returnTypeContracts,
	name string,
) {
	start := skipTrivia(edits.file.Text(), body.Pos())

	var prefix strings.Builder

	prefix.WriteString(settings.OpenParenthesis)

	for _, check := range entry {
		prefix.WriteString(check + ", ")
	}

	if checker := analyzer.exitChecker(edits, body, returns); checker != "" {
		edits.insert(start, prefix.String()+edits.exitHelper(returns)+"((")
		location := analyzer.location(edits.file, body)
		edits.insertClosing(start, body.End(), "), "+edits.returnCheckArguments(checker, name, location)+"))")

		return
	}

	if len(entry) > settings.EmptyLength {
		edits.insert(start, prefix.String()+settings.OpenParenthesis)
		edits.insertClosing(start, body.End(), "))")
	}
}

// statementBeforeChecks is the last statement of a function that has to stay
// before the checks, or nil: a directive such as "use server", which counts only
// before every other statement, or a leading super(...) call.
func statementBeforeChecks(functionNode *shimast.Node) *shimast.Node {
	var last *shimast.Node

	for _, statement := range functionNode.Body().AsBlock().Statements.Nodes {
		switch {
		case isDirective(statement):
			last = statement
		case functionNode.Kind == shimast.KindConstructor && isSuperCall(statement):
			return statement
		default:
			return last
		}
	}

	return last
}

func isSuperCall(node *shimast.Node) bool {
	if node.Kind != shimast.KindExpressionStatement {
		return false
	}

	expression := node.AsExpressionStatement().Expression

	return expression.Kind == shimast.KindCallExpression &&
		expression.AsCallExpression().Expression.Kind == shimast.KindSuperKeyword
}

func (analyzer *Analyzer) wrapReturns(
	edits *fileEdits,
	node *shimast.Node,
	returns returnTypeContracts,
	name string,
) {
	if returns.shape.kind == shapeAnything {
		return
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassDeclaration ||
			child.Kind == shimast.KindClassExpression {
			return false
		}

		if child.Kind == shimast.KindReturnStatement {
			analyzer.wrapReturn(edits, child, returns, name)
		}

		analyzer.wrapReturns(edits, child, returns, name)

		return false
	})
}

// wrapReturn wraps the expression of a return statement in the exit check.
func (analyzer *Analyzer) wrapReturn(
	edits *fileEdits,
	statement *shimast.Node,
	returns returnTypeContracts,
	name string,
) {
	expression := statement.AsReturnStatement().Expression
	if expression == nil {
		return
	}

	checker := analyzer.exitChecker(edits, expression, returns)
	if checker == "" {
		return
	}

	start := skipTrivia(edits.file.Text(), expression.Pos())
	edits.insert(start, edits.exitHelper(returns)+"((")
	edits.insertClosing(
		start,
		expression.End(),
		"), "+edits.returnCheckArguments(
			checker,
			name,
			analyzer.location(edits.file, expression),
		)+settings.CloseParenthesis,
	)
}

// exitChecker is the check of what a function returns, or "" for one that needs none. The Promise
// of runForever gives no value, so nothing is left to check.
func (analyzer *Analyzer) exitChecker(
	edits *fileEdits, expression *shimast.Node, returns returnTypeContracts,
) string {
	if returns.resolves && analyzer.callsRunForever(expression) {
		return ""
	}

	return edits.checkerName(returns.shape)
}

// returnCheckArguments renders the arguments after the value of the exit check.
func (edits *fileEdits) returnCheckArguments(checker, name, location string) string {
	return edits.prefix + checker + argumentSeparator + javaScriptString(name+" return value") + argumentSeparator +
		javaScriptString(location)
}

// render applies the edits and appends the check helpers on a new last line.
// A module whose helpers check arrays also captures Array.isArray before its
// first statement, on the same line, so that a check called while the module
// loads already has it and a global patched later cannot weaken it.
func (edits *fileEdits) render() string {
	names := slices.Sorted(maps.Keys(edits.helpers))

	var helpers strings.Builder

	if len(names) > settings.EmptyLength {
		var checks strings.Builder
		for _, helperName := range names {
			checks.WriteString(edits.shapeHelperSource(helperName, edits.helpers[helperName]))
		}

		// The checks tell which shared helpers they need.
		helpers.WriteString(edits.sharedHelpersSource())
		helpers.WriteString(checks.String())
	}

	helpers.WriteString(edits.guardHelpersSource())
	helpers.WriteString(edits.cycleHelpersSource())

	edits.captureLibrary()
	edits.sortEdits()

	rendered := edits.renderBetween(settings.EmptyLength, len(edits.file.Text()), func(edit) bool { return true })

	if helpers.Len() > settings.EmptyLength {
		rendered += newline + helpers.String() + newline
	}

	return rendered
}

// captureLibrary keeps the functions of the library that the helpers call, in front of the
// first statement.
func (edits *fileEdits) captureLibrary() {
	captures := edits.typeTestCaptures() + edits.classCaptures() + edits.caseCaptures() + edits.visitCaptures()

	if edits.checksCycles {
		captures += edits.cycleCaptures()
	}

	if edits.copiesSteps {
		captures += edits.capture(iteratorKey, anyType, globalObject+"Symbol.iterator") +
			edits.capture(listIterator, anyType, globalObject+"Array.prototype["+globalObject+"Symbol.iterator]")
	}

	if edits.readsOwn {
		// The declarations of a library before ES2022 have no Object.hasOwn.
		captures += edits.capture(hasOwnHelper,
			"((value: object, name: string) => boolean)", boundMethod("Object.prototype.hasOwnProperty"))
	}

	if captures != "" {
		edits.insert(edits.firstStatementPosition(), captures)
	}
}

// typeTestCaptures keep the functions that tell a list and a typed array apart from an object.
func (edits *fileEdits) typeTestCaptures() string {
	captures, asksLists := "", edits.checksTypes || edits.asksSizes()
	if edits.checksArrays || edits.checksCycles || asksLists {
		captures = edits.capture(isArrayHelper, "((value: unknown) => value is any[])", globalObject+"Array.isArray")
	}

	if asksLists {
		captures += edits.capture(isViewHelper, anyType, globalObject+"ArrayBuffer.isView")
	}

	return captures
}

// renderNode renders a node with the edits in it, and nothing without a node.
func (edits *fileEdits) renderNode(node *shimast.Node) string {
	if node == nil {
		return ""
	}

	start, end := edits.startOf(node), node.End()

	return edits.renderBetween(start, end, func(inner edit) bool {
		return inner.position > start && inner.position < end
	})
}

// sortEdits orders the edits by their position, and at the same one the texts that close a
// check first.
func (edits *fileEdits) sortEdits() {
	slices.SortFunc(edits.edits, func(first, second edit) int {
		return cmp.Or(
			cmp.Compare(first.position, second.position), cmp.Compare(first.rank, second.rank),
			cmp.Compare(first.start, second.start), cmp.Compare(first.sequence, second.sequence),
		)
	})
}

// renderBetween renders the text between two positions with the sorted edits that belong
// to it. Those in a node that is moved stand in the text of that node.
func (edits *fileEdits) renderBetween(start, end int, belongs func(change edit) bool) string {
	var rendered strings.Builder

	text := edits.file.Text()
	written := start

	for _, change := range edits.placedBetween(start, end) {
		if change.position < written || !belongs(change) {
			continue
		}

		rendered.WriteString(text[written:change.position])
		rendered.WriteString(change.text)

		written = change.position

		if change.replaced != nil {
			written = change.replaced.End()
		}

		rendered.WriteString(edits.renderNode(change.moved) + change.behind)
	}

	rendered.WriteString(text[written:end])

	return rendered.String()
}

// placedBetween are the edits of a part of the text, found without a look at the other ones,
// because every moved node asks for its own.
func (edits *fileEdits) placedBetween(start, end int) []edit {
	first, _ := slices.BinarySearchFunc(edits.edits, start, func(change edit, position int) int {
		return cmp.Compare(change.position, position)
	})
	inside := edits.edits[first:]

	behind := slices.IndexFunc(inside, func(change edit) bool { return change.position > end })
	if behind < settings.Zero {
		return inside
	}

	return inside[:behind]
}

// capture generates what keeps a function of the platform as it was when the module loaded, so
// that one replaced later cannot weaken the checks. In a cycle of modules another one can call
// a function of this module before its first statement runs: a constant could not be read yet,
// while the variable is undefined and the function reads the platform itself.
func (edits *fileEdits) capture(helper, typeText, source string) string {
	kept := edits.prefix + helper + keptSuffix

	return "var " + kept + ": " + typeText + " | undefined = " + source + endStatement +
		functionKeyword + edits.prefix + helper + "(): " + typeText + " { return " + kept + " ?? " + source + endBlock
}

// boundMethod is a method of the platform as a function that takes its object first.
func boundMethod(method string) string {
	return globalObject + "Function.prototype.call.bind(" + globalObject + method + settings.CloseParenthesis
}

// firstStatementPosition is where the first statement after the directive
// prologue ("use strict", "use client") starts: code inserted there runs
// before every other statement of the module and keeps the directives first. The
// compiler puts a statement of its own before the one behind a comment with
// @typedef or @import, and the place of that one is in the comment.
func (edits *fileEdits) firstStatementPosition() int {
	statements := edits.file.Statements.Nodes
	for _, statement := range statements {
		if !isDirective(statement) && statement.Flags&shimast.NodeFlagsReparsed == noFlags {
			return skipTrivia(edits.file.Text(), statement.Pos())
		}
	}

	return len(edits.file.Text())
}

// isDirective reports whether a statement is a string literal expression
// statement, as the directives of a prologue are.
func isDirective(statement *shimast.Node) bool {
	return statement.Kind == shimast.KindExpressionStatement &&
		statement.AsExpressionStatement().Expression.Kind == shimast.KindStringLiteral
}
