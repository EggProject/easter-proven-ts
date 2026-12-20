package analyze

import (
	"fmt"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/diagnostic"
)

func formatError(format string, arguments ...any) error { return fmt.Errorf(format, arguments...) }

// functionName names a function-like node for messages.
func functionName(functionNode *shimast.Node) string {
	if functionNode.Kind == shimast.KindConstructor {
		if classNode := functionNode.Parent; classNode != nil && classNode.Name() != nil {
			return classNode.Name().Text() + ".constructor"
		}

		return "constructor"
	}

	if name := functionNode.Name(); name != nil && name.Kind == shimast.KindIdentifier {
		if functionNode.Parent != nil &&
			(functionNode.Parent.Kind == shimast.KindClassDeclaration || functionNode.Parent.Kind == shimast.KindClassExpression) &&
			functionNode.Parent.Name() != nil {
			return functionNode.Parent.Name().Text() + "." + name.Text()
		}

		return name.Text()
	}

	if node := functionNode.Parent; node != nil {
		switch node.Kind {
		case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
			if nameNode := node.Name(); nameNode != nil && nameNode.Kind == shimast.KindIdentifier {
				return nameNode.Text()
			}
		}
	}

	return "(anonymous function)"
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
	}

	return false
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

	switch functionNode.Kind {
	case shimast.KindConstructor, shimast.KindSetAccessor:
		return len(analyzer.diagnostics) == before
	}

	if functionNode.Type() == nil {
		at := functionNode.Name()
		if at == nil {
			at = functionNode
		}

		analyzer.report(file, at, diagnostic.MissingReturnType, name+" needs an explicit return type annotation.")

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
					"Contract types can only be declared in %s. Use one of its contracts (NonNegative, PositiveInt, NonEmptyString, Percent) or add a new contract to the library.",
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
