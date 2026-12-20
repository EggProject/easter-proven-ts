package analyze

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// edit inserts text at position.
type edit struct {
	text     string
	position int
	sequence int
}

// fileEdits collects the runtime checks for one source file.
type fileEdits struct {
	file    *shimast.SourceFile
	helpers map[string]*shape
	names   map[*shape]string
	prefix  string
	edits   []edit
}

func newFileEdits(file *shimast.SourceFile) *fileEdits {
	const prefixBytes = 4

	sum := sha256.Sum256([]byte(file.FileName()))

	return &fileEdits{
		file:    file,
		prefix:  "__easterProvenTs_" + hex.EncodeToString(sum[:prefixBytes]) + "_",
		helpers: map[string]*shape{},
		names:   map[*shape]string{},
		edits:   nil,
	}
}

func (edits *fileEdits) insert(position int, text string) {
	edits.edits = append(edits.edits, edit{position: position, text: text, sequence: len(edits.edits)})
}

// javaScriptString renders text as a JavaScript string literal (JSON
// escaping, which also escapes U+2028 and U+2029).
func javaScriptString(text string) string {
	var builder strings.Builder

	encoder := json.NewEncoder(&builder)
	encoder.SetEscapeHTML(false)

	encodeError := encoder.Encode(text)
	if encodeError != nil {
		// A string always encodes, and a strings.Builder never fails to write.
		panic(encodeError)
	}

	return strings.TrimSuffix(builder.String(), newline)
}

// checkCall renders a call of the generated check of a shape for the value
// expression text, or "" when the shape asks for no check.
func (edits *fileEdits) checkCall(current *shape, text, path, location string) string {
	name := edits.checkerName(current)
	if name == "" {
		return ""
	}

	return edits.prefix + checkHelper + openParenthesis + text + argumentSeparator + edits.prefix + name +
		argumentSeparator + javaScriptString(path) + argumentSeparator + javaScriptString(location) + closeParenthesis
}

// instrument adds entry checks for every parameter and exit checks for every
// return whose declared type asks for a check: a library contract, a bare
// number, string or boolean, or a structure (object, array, union, Map, Set,
// class) whose parts ask for checks. All insertions stay on their original
// line, so emitted line numbers are unchanged.
func (analyzer *Analyzer) instrument(edits *fileEdits, functionNode *shimast.Node, returnShape *shape) {
	body := functionNode.Body()
	if body == nil {
		return
	}

	name := functionName(functionNode)
	entry := analyzer.entryChecks(edits, functionNode, name)

	if body.Kind == shimast.KindBlock {
		analyzer.instrumentBlock(edits, functionNode, entry, returnShape, name)

		return
	}

	analyzer.instrumentExpressionBody(edits, body, entry, returnShape, name)
}

// entryChecks renders the check of every parameter whose declared type has
// a condition.
func (analyzer *Analyzer) entryChecks(edits *fileEdits, functionNode *shimast.Node, name string) []string {
	var entry []string

	for _, parameter := range functionNode.Parameters() {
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
		parameter.Name().Kind != shimast.KindIdentifier ||
		parameterDeclaration.DotDotDotToken != nil ||
		isThisParameter(parameter) {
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
		return openParenthesis + parameterName + " === undefined || " + call + closeParenthesis, true
	}

	return call, true
}

// instrumentBlock inserts the entry checks after the opening brace (after a
// leading super(...) call in a constructor) and wraps every return.
func (analyzer *Analyzer) instrumentBlock(
	edits *fileEdits,
	functionNode *shimast.Node,
	entry []string,
	returnShape *shape,
	name string,
) {
	body := functionNode.Body()
	position := skipTrivia(edits.file.Text(), body.Pos()) + len("{")

	if functionNode.Kind == shimast.KindConstructor {
		// Keep a leading super(...) call first.
		statements := body.AsBlock().Statements.Nodes
		if len(statements) > emptyLength && isSuperCall(statements[firstElement]) {
			position = statements[firstElement].End()
		}
	}

	if len(entry) > emptyLength {
		edits.insert(position, " "+strings.Join(entry, "; ")+";")
	}

	analyzer.wrapReturns(edits, body, returnShape, name)
}

// instrumentExpressionBody wraps the body of an expression-bodied arrow
// function in a comma expression that runs the entry checks first.
func (analyzer *Analyzer) instrumentExpressionBody(
	edits *fileEdits,
	body *shimast.Node,
	entry []string,
	returnShape *shape,
	name string,
) {
	start := skipTrivia(edits.file.Text(), body.Pos())

	var prefix strings.Builder

	prefix.WriteString(openParenthesis)

	for _, check := range entry {
		prefix.WriteString(check + ", ")
	}

	if checker := edits.checkerName(returnShape); checker != "" {
		edits.insert(start, prefix.String()+edits.prefix+checkHelper+"((")
		location := analyzer.location(edits.file, body)
		edits.insert(body.End(), "), "+edits.returnCheckArguments(checker, name, location)+"))")

		return
	}

	if len(entry) > emptyLength {
		edits.insert(start, prefix.String()+openParenthesis)
		edits.insert(body.End(), "))")
	}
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
	returnShape *shape,
	name string,
) {
	if edits.checkerName(returnShape) == "" {
		return
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassDeclaration ||
			child.Kind == shimast.KindClassExpression {
			return false
		}

		if child.Kind == shimast.KindReturnStatement {
			analyzer.wrapReturn(edits, child, returnShape, name)
		}

		analyzer.wrapReturns(edits, child, returnShape, name)

		return false
	})
}

// wrapReturn wraps the expression of a return statement in the exit check.
func (analyzer *Analyzer) wrapReturn(
	edits *fileEdits,
	statement *shimast.Node,
	returnShape *shape,
	name string,
) {
	expression := statement.AsReturnStatement().Expression
	if expression == nil {
		return
	}

	start := skipTrivia(edits.file.Text(), expression.Pos())
	checker := edits.checkerName(returnShape)
	edits.insert(start, edits.prefix+checkHelper+"((")
	edits.insert(
		expression.End(),
		"), "+edits.returnCheckArguments(checker, name, analyzer.location(edits.file, expression))+closeParenthesis,
	)
}

// returnCheckArguments renders the arguments after the value of the exit check.
func (edits *fileEdits) returnCheckArguments(checker, name, location string) string {
	return edits.prefix + checker + argumentSeparator + javaScriptString(name+" return value") + argumentSeparator +
		javaScriptString(location)
}

// render applies the edits and appends the check helpers on a new last line.
func (edits *fileEdits) render() string {
	text := edits.file.Text()
	ordered := slices.Clone(edits.edits)
	// From the end of the text backwards, so that every position is still
	// valid when its text is inserted.
	slices.SortStableFunc(ordered, func(first, second edit) int {
		return cmp.Or(cmp.Compare(second.position, first.position), cmp.Compare(second.sequence, first.sequence))
	})

	for _, change := range ordered {
		text = text[:change.position] + change.text + text[change.position:]
	}

	names := slices.Sorted(maps.Keys(edits.helpers))

	var builder strings.Builder
	builder.WriteString(text)

	if len(names) > emptyLength {
		builder.WriteString(newline)
		builder.WriteString(edits.sharedHelpersSource())

		for _, helperName := range names {
			builder.WriteString(edits.shapeHelperSource(helperName, edits.helpers[helperName]))
		}

		builder.WriteString(newline)
	}

	return builder.String()
}
