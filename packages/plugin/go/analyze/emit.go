package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// edit replaces text[pos:pos+del] with text.
type edit struct {
	text     string
	position int
	deleted  int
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
	sum := sha256.Sum256([]byte(file.FileName()))

	return &fileEdits{
		file:    file,
		prefix:  "__tsContracts_" + hex.EncodeToString(sum[:4]) + "_",
		helpers: map[string]*Contract{},
	}
}

func (edits *fileEdits) add(position, deleted int, text string) {
	edits.edits = append(
		edits.edits,
		edit{position: position, deleted: deleted, text: text, sequence: len(edits.edits)},
	)
}

func (edits *fileEdits) helper(contract *Contract) string {
	edits.helpers[contract.Name] = contract

	return edits.prefix + contract.Name
}

// jsString renders s as a JavaScript string literal (JSON escaping, which
// also escapes U+2028 and U+2029).
func javaScriptString(text string) string {
	var builder strings.Builder

	encoder := json.NewEncoder(&builder)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text)

	return strings.TrimSuffix(builder.String(), "\n")
}

// checkCall renders a call of the generated check for value expression v.
func (edits *fileEdits) checkCall(contract *Contract, text, site string) string {
	return edits.helper(contract) + "(" + text + ", " + javaScriptString(site) + ")"
}

// instrument adds entry checks for every parameter and exit checks for every
// return whose declared type has a condition (a library contract or a bare
// number, string or boolean). All insertions
// stay on their original line, so emitted line numbers are unchanged.
func (analyzer *Analyzer) instrument(edits *fileEdits, functionNode *shimast.Node, returnContract *Contract) {
	body := functionNode.Body()
	if body == nil {
		return
	}

	name := functionName(functionNode)

	var entry []string

	for _, parameter := range functionNode.Parameters() {
		parameterDeclaration := parameter.AsParameterDeclaration()
		if parameterDeclaration.Type == nil || parameter.Name() == nil ||
			parameter.Name().Kind != shimast.KindIdentifier ||
			parameterDeclaration.DotDotDotToken != nil ||
			parameter.Name().Text() == "this" {
			continue
		}

		contract := analyzer.conditionOf(parameterDeclaration.Type)
		if contract == nil || contract.DefinitionError != nil {
			continue
		}

		parameterName := parameter.Name().Text()
		site := name + " parameter " + parameterName + " (" + analyzer.location(edits.file, parameter) + ")"

		call := edits.checkCall(contract, parameterName, site)
		if parameterDeclaration.QuestionToken != nil {
			call = "(" + parameterName + " === undefined || " + call + ")"
		}

		entry = append(entry, call)
	}

	text := edits.file.Text()
	if body.Kind == shimast.KindBlock {
		at := skipTrivia(text, body.Pos()) + 1 // after "{"
		if functionNode.Kind == shimast.KindConstructor {
			// Keep a leading super(...) call first.
			statements := body.AsBlock().Statements.Nodes
			if len(statements) > 0 && isSuperCall(statements[0]) {
				at = statements[0].End()
			}
		}

		if len(entry) > 0 {
			edits.add(at, 0, " "+strings.Join(entry, "; ")+";")
		}

		if returnContract != nil {
			analyzer.wrapReturns(edits, functionNode, body, returnContract, name)
		}

		return
	}
	// Expression-bodied arrow function.
	start := skipTrivia(text, body.Pos())

	prefix := "("

	var prefixSb107 strings.Builder
	for _, text := range entry {
		prefixSb107.WriteString(text + ", ")
	}

	prefix += prefixSb107.String()

	if returnContract != nil {
		site := name + " return value (" + analyzer.location(edits.file, body) + ")"
		edits.add(start, 0, prefix+edits.helper(returnContract)+"((")
		edits.add(body.End(), 0, "), "+javaScriptString(site)+"))")
	} else if len(entry) > 0 {
		edits.add(start, 0, prefix+"(")
		edits.add(body.End(), 0, "))")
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
	functionNode, node *shimast.Node,
	returnContract *Contract,
	name string,
) {
	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindClassDeclaration ||
			child.Kind == shimast.KindClassExpression {
			return false
		}

		if child.Kind == shimast.KindReturnStatement {
			if expression := child.AsReturnStatement().Expression; expression != nil {
				start := skipTrivia(edits.file.Text(), expression.Pos())
				site := name + " return value (" + analyzer.location(edits.file, expression) + ")"
				edits.add(start, 0, edits.helper(returnContract)+"((")
				edits.add(expression.End(), 0, "), "+javaScriptString(site)+")")
			}
		}

		analyzer.wrapReturns(edits, functionNode, child, returnContract, name)

		return false
	})
}

// render applies the edits and appends the check helpers on a new last line.
func (edits *fileEdits) render() string {
	text := edits.file.Text()
	ordered := append([]edit(nil), edits.edits...)
	sort.SliceStable(ordered, func(index, innerIndex int) bool {
		if ordered[index].position != ordered[innerIndex].position {
			return ordered[index].position > ordered[innerIndex].position
		}

		return ordered[index].sequence > ordered[innerIndex].sequence
	})

	for _, change := range ordered {
		text = text[:change.position] + change.text + text[change.position+change.deleted:]
	}

	names := make([]string, 0, len(edits.helpers))
	for helperName := range edits.helpers {
		names = append(names, helperName)
	}

	sort.Strings(names)

	var builder strings.Builder
	builder.WriteString(text)

	if len(names) > 0 {
		builder.WriteString("\n")

		for _, text := range names {
			builder.WriteString(helperSource(edits.prefix+text, edits.helpers[text]))
		}

		builder.WriteString("\n")
	}

	return builder.String()
}

// helperSource generates one runtime check: the typeof of the base type and,
// for a library contract, the condition generated from the parsed predicate AST.
// The predicate's source text never reaches the output; the message uses the
// canonical rendering of the AST, as a JSON-escaped string literal.
func helperSource(name string, contract *Contract) string {
	label := javaScriptString("[ts-contracts] contract " + contract.Label() + " violated at ")

	check := "typeof v === " + javaScriptString(contract.Primitive)
	if contract.Predicate != nil {
		check += " && " + contract.Predicate.JavaScript("v")
	}

	return "function " + name + "(value: unknown, site: string): any { const v: any = value; if (!(" + check + ")) { " +
		"const e = new RangeError(" + label + " + site + \": got \" + (typeof v === \"number\" ? (v === 0 && 1 / v < 0 ? \"-0\" : \"\" + v) : typeof v === \"string\" ? JSON.stringify(v) : typeof v)); " +
		"e.name = \"ContractViolation\"; throw e; } return value; } "
}
