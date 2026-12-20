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
	helpers map[string]*Contract
	prefix  string
	edits   []edit
}

func newFileEdits(file *shimast.SourceFile) *fileEdits {
	const prefixBytes = 4

	sum := sha256.Sum256([]byte(file.FileName()))

	return &fileEdits{
		file:    file,
		prefix:  "__typeScriptContracts_" + hex.EncodeToString(sum[:prefixBytes]) + "_",
		helpers: map[string]*Contract{},
		edits:   nil,
	}
}

func (edits *fileEdits) insert(position int, text string) {
	edits.edits = append(edits.edits, edit{position: position, text: text, sequence: len(edits.edits)})
}

func (edits *fileEdits) helper(contract *Contract) string {
	edits.helpers[contract.Name] = contract

	return edits.prefix + contract.Name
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

// checkCall renders a call of the generated check for the value expression text.
func (edits *fileEdits) checkCall(contract *Contract, text, site string) string {
	return edits.helper(contract) + "(" + text + ", " + javaScriptString(site) + ")"
}

// instrument adds entry checks for every parameter and exit checks for every
// return whose declared type has a condition (a library contract or a bare
// number, string or boolean). All insertions stay on their original line, so
// emitted line numbers are unchanged.
func (analyzer *Analyzer) instrument(edits *fileEdits, functionNode *shimast.Node, returnContract *Contract) {
	body := functionNode.Body()
	if body == nil {
		return
	}

	name := functionName(functionNode)
	entry := analyzer.entryChecks(edits, functionNode, name)

	if body.Kind == shimast.KindBlock {
		analyzer.instrumentBlock(edits, functionNode, entry, returnContract, name)

		return
	}

	analyzer.instrumentExpressionBody(edits, body, entry, returnContract, name)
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

	contract := analyzer.conditionOf(parameterDeclaration.Type)
	if contract == nil || contract.DefinitionError != nil {
		return "", false
	}

	parameterName := parameter.Name().Text()
	site := name + " parameter " + parameterName + " (" + analyzer.location(edits.file, parameter) + ")"

	call := edits.checkCall(contract, parameterName, site)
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
	returnContract *Contract,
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

	if returnContract != nil {
		analyzer.wrapReturns(edits, body, returnContract, name)
	}
}

// instrumentExpressionBody wraps the body of an expression-bodied arrow
// function in a comma expression that runs the entry checks first.
func (analyzer *Analyzer) instrumentExpressionBody(
	edits *fileEdits,
	body *shimast.Node,
	entry []string,
	returnContract *Contract,
	name string,
) {
	start := skipTrivia(edits.file.Text(), body.Pos())

	var prefix strings.Builder

	prefix.WriteString(openParenthesis)

	for _, check := range entry {
		prefix.WriteString(check + ", ")
	}

	if returnContract != nil {
		site := name + " return value (" + analyzer.location(edits.file, body) + closeParenthesis
		edits.insert(start, prefix.String()+edits.helper(returnContract)+"((")
		edits.insert(body.End(), "), "+javaScriptString(site)+"))")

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
	returnContract *Contract,
	name string,
) {
	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassDeclaration ||
			child.Kind == shimast.KindClassExpression {
			return false
		}

		if child.Kind == shimast.KindReturnStatement {
			analyzer.wrapReturn(edits, child, returnContract, name)
		}

		analyzer.wrapReturns(edits, child, returnContract, name)

		return false
	})
}

// wrapReturn wraps the expression of a return statement in the exit check.
func (analyzer *Analyzer) wrapReturn(
	edits *fileEdits,
	statement *shimast.Node,
	returnContract *Contract,
	name string,
) {
	expression := statement.AsReturnStatement().Expression
	if expression == nil {
		return
	}

	start := skipTrivia(edits.file.Text(), expression.Pos())
	site := name + " return value (" + analyzer.location(edits.file, expression) + closeParenthesis
	edits.insert(start, edits.helper(returnContract)+"((")
	edits.insert(expression.End(), "), "+javaScriptString(site)+closeParenthesis)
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

		for _, helperName := range names {
			builder.WriteString(helperSource(edits.prefix+helperName, edits.helpers[helperName]))
		}

		builder.WriteString(newline)
	}

	return builder.String()
}

// helperSource generates one runtime check: the typeof of the base type and,
// for a library contract, the condition generated from the parsed predicate
// syntax tree. The predicate's source text never reaches the output; the
// message uses the canonical rendering of the syntax tree, as a JSON-escaped
// string literal.
func helperSource(name string, contract *Contract) string {
	label := javaScriptString("[typescript-contracts] contract " + contract.Label() + " violated at ")

	check := "typeof checked === " + javaScriptString(contract.Primitive)
	if contract.Predicate != nil {
		check += " && " + contract.Predicate.JavaScript("checked")
	}

	return "function " + name + "(value: unknown, site: string): any { const checked: any = value; " +
		"if (!(" + check + ")) { " +
		"const violation = new RangeError(" + label + " + site + \": got \" + " +
		"(typeof checked === \"number\" ? (checked === 0 && 1 / checked < 0 ? \"-0\" : \"\" + checked) : " +
		"typeof checked === \"string\" ? JSON.stringify(checked) : typeof checked)); " +
		"violation.name = \"ContractViolation\"; throw violation; } return value; } "
}
