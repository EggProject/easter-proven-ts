package analyze

import (
	"fmt"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/diagnostic"
)

// ContractDefinitionError reports a contract in the library whose
// definition is not a valid Contract<Base, Condition>.
type ContractDefinitionError struct {
	Message string
}

func (definitionError *ContractDefinitionError) Error() string { return definitionError.Message }

// functionName names a function-like node for messages.
func functionName(functionNode *shimast.Node) string {
	parent := functionNode.Parent

	if functionNode.Kind == shimast.KindConstructor {
		if parent != nil && parent.Name() != nil {
			return parent.Name().Text() + ".constructor"
		}

		return "constructor"
	}

	if name := functionNode.Name(); name != nil && name.Kind == shimast.KindIdentifier {
		if isClass(parent) && parent.Name() != nil {
			return parent.Name().Text() + "." + name.Text()
		}

		return name.Text()
	}

	if name := assignedName(parent); name != "" {
		return name
	}

	return "(anonymous function)"
}

func isClass(node *shimast.Node) bool {
	return node != nil && (node.Kind == shimast.KindClassDeclaration || node.Kind == shimast.KindClassExpression)
}

// assignedName is the identifier a function expression is stored in, or "".
func assignedName(parent *shimast.Node) string {
	if parent == nil {
		return ""
	}

	switch parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if name := parent.Name(); name != nil && name.Kind == shimast.KindIdentifier {
			return name.Text()
		}
	default:
	}

	return ""
}

// isRuleFunction reports whether rule 1 applies: every function, method,
// accessor and constructor, including function and arrow expressions passed
// inline as callbacks. Type-only signatures (in interfaces and function
// types) are types, not functions.
func isRuleFunction(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindMethodDeclaration, shimast.KindConstructor,
		shimast.KindGetAccessor, shimast.KindSetAccessor, shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	default:
		return false
	}
}

// checkSignature applies rule 1 and reports whether the signature is
// valid. A function with an invalid signature is not proven: its errors
// already fail the build and a proof attempt would only add noise.
func (analyzer *Analyzer) checkSignature(file *shimast.SourceFile, functionNode *shimast.Node) bool {
	before := len(analyzer.diagnostics)

	name := functionName(functionNode)
	for _, parameter := range functionNode.Parameters() {
		parameterDeclaration := parameter.AsParameterDeclaration()
		if parameterDeclaration.Type == nil {
			if parameter.Name() != nil && parameter.Name().Kind == shimast.KindIdentifier &&
				parameter.Name().Text() == "this" {
				continue
			}

			analyzer.report(
				file,
				parameter,
				diagnostic.MissingParameterType,
				fmt.Sprintf(
					"Parameter %s of %s needs an explicit type annotation.",
					nodeText(file, parameter.Name()),
					name,
				),
			)
		}
	}

	if functionNode.Kind == shimast.KindConstructor || functionNode.Kind == shimast.KindSetAccessor {
		return len(analyzer.diagnostics) == before
	}

	if functionNode.Type() == nil {
		reported := functionNode.Name()
		if reported == nil {
			reported = functionNode
		}

		analyzer.report(file, reported, diagnostic.MissingReturnType, name+" needs an explicit return type annotation.")

		return false
	}

	return len(analyzer.diagnostics) == before
}

// checkForeignContracts reports every use of the library's Contract helper
// outside the library package (rule 2).
func (analyzer *Analyzer) checkForeignContracts(file *shimast.SourceFile) {
	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if node.Kind == shimast.KindTypeReference && analyzer.isContractHelper(node) {
			analyzer.report(
				file,
				node,
				diagnostic.ForeignContract,
				fmt.Sprintf(
					"Contract types can only be declared in %s. Use one of its contracts "+
						"(NonNegative, PositiveInt, NonEmptyString, Percent) or add a new contract to the library.",
					LibraryPackage,
				),
			)
		}

		node.ForEachChild(func(node *shimast.Node) bool {
			visit(node)

			return false
		})
	}
	visit(file.AsNode())
}

func nodeText(file *shimast.SourceFile, node *shimast.Node) string {
	if node == nil {
		return "?"
	}

	text := file.Text()

	start := skipTrivia(text, node.Pos())
	if start > node.End() {
		return "?"
	}

	return text[start:node.End()]
}
