package analyze

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimstringutil "github.com/microsoft/typescript-go/shim/stringutil"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// edit inserts text at position. Of two edits at the same position, the text of
// the one with the smaller sequence stands first.
type edit struct {
	text     string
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
}

func newFileEdits(analyzer *Analyzer, file *shimast.SourceFile) *fileEdits {
	// The path in the project is the same in every folder. Two projects can have the same one, and
	// files that are no modules share their names on a page, so the text tells them apart.
	sum := sha256.Sum256([]byte(analyzer.relativeName(file) + newline + file.Text()))

	return &fileEdits{
		analyzer: analyzer,
		file:     file,
		prefix:   settings.GeneratedNamePrefix + hex.EncodeToString(sum[:settings.GeneratedNameHashBytes]) + "_",
		helpers:  map[string]*shape{},
		names:    map[*shape]string{},
		edits:    nil,

		lastNumbers: map[string]int{},

		checksArrays:   false,
		readsOwn:       false,
		checksResolved: false,
		checksPatterns: false,
		checksCase:     false,
		visits:         false,
		recursions:     map[*shape]recursion{},
		classes:        map[string]bool{},
	}
}

func (edits *fileEdits) insert(position int, text string) {
	edits.edits = append(edits.edits, edit{position: position, text: text, sequence: len(edits.edits)})
}

// insertClosing inserts the text that closes a check, before every closing text
// inserted earlier at the same position. Two checked expressions that end at the
// same position lie one inside the other, and visit reaches the function around
// the other one first, so the later text belongs to the inner check, which has to
// be closed first.
func (edits *fileEdits) insertClosing(position int, text string) {
	edits.edits = append(edits.edits, edit{position: position, text: text, sequence: -len(edits.edits)})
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
		return settings.OpenParenthesis + parameterName + " === undefined || " + call + settings.CloseParenthesis, true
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
		checks := strings.Join(entry, endStatement) + ";"

		if first := statementBeforeChecks(functionNode); first != nil {
			// The semicolon ends a statement that is written without one.
			edits.insert(first.End(), endStatement+checks)
		} else {
			edits.insert(skipTrivia(edits.file.Text(), body.Pos())+len("{"), " "+checks)
		}
	}

	analyzer.wrapReturns(edits, body, returns, name)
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

	if checker := edits.checkerName(returns.shape); checker != "" {
		edits.insert(start, prefix.String()+edits.exitHelper(returns)+"((")
		location := analyzer.location(edits.file, body)
		edits.insertClosing(body.End(), "), "+edits.returnCheckArguments(checker, name, location)+"))")

		return
	}

	if len(entry) > settings.EmptyLength {
		edits.insert(start, prefix.String()+settings.OpenParenthesis)
		edits.insertClosing(body.End(), "))")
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
	if edits.checkerName(returns.shape) == "" {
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

	start := skipTrivia(edits.file.Text(), expression.Pos())
	checker := edits.checkerName(returns.shape)
	edits.insert(start, edits.exitHelper(returns)+"((")
	edits.insertClosing(
		expression.End(),
		"), "+edits.returnCheckArguments(
			checker,
			name,
			analyzer.location(edits.file, expression),
		)+settings.CloseParenthesis,
	)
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
		helpers.WriteString(newline)
		helpers.WriteString(edits.sharedHelpersSource())
		helpers.WriteString(checks.String())
		helpers.WriteString(newline)
	}

	if edits.checksArrays {
		edits.insert(edits.firstStatementPosition(),
			edits.capture(isArrayHelper, "((value: unknown) => value is any[])", globalObject+"Array.isArray"))
	}

	if edits.readsOwn {
		// The declarations of a library before ES2022 have no Object.hasOwn.
		edits.insert(edits.firstStatementPosition(), edits.capture(hasOwnHelper,
			"((value: object, name: string) => boolean)", boundMethod("Object.prototype.hasOwnProperty")))
	}

	if captures := edits.classCaptures() + edits.caseCaptures() + edits.visitCaptures(); captures != "" {
		edits.insert(edits.firstStatementPosition(), captures)
	}

	slices.SortFunc(edits.edits, func(first, second edit) int {
		return cmp.Or(cmp.Compare(first.position, second.position), cmp.Compare(first.sequence, second.sequence))
	})

	text := edits.file.Text()

	var (
		rendered strings.Builder
		written  int
	)

	for _, change := range edits.edits {
		rendered.WriteString(text[written:change.position])
		rendered.WriteString(change.text)

		written = change.position
	}

	rendered.WriteString(text[written:])
	rendered.WriteString(helpers.String())

	return rendered.String()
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
