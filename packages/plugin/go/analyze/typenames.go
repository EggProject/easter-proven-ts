package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// referencedName is the name in a written type that refers to a declaration:
// of a reference, of import("...").Item, of a type that is extended, and of
// typeof value. It is nil for any other type.
func referencedName(typeNode *shimast.Node) *shimast.Node {
	switch typeNode.Kind {
	case shimast.KindTypeReference:
		return typeNode.AsTypeReferenceNode().TypeName
	case shimast.KindImportType:
		return typeNode.AsImportTypeNode().Qualifier
	case shimast.KindExpressionWithTypeArguments:
		return typeNode.Expression()
	case shimast.KindTypeQuery:
		return typeNode.AsTypeQueryNode().ExprName
	default:
		return nil
	}
}

// valueTypeShape resolves typeof value.
func (analyzer *Analyzer) valueTypeShape(typeNode *shimast.Node) *shape {
	if analyzer.isThisType(typeNode) {
		return analyzer.thisShape(typeNode)
	}

	// The value of this in a static member is the class or one that extends it.
	symbol := resolveTypeSymbol(analyzer.checker, referencedName(typeNode))
	if symbol == nil || isThisName(typeNode) || typeNode.TypeArguments() != nil ||
		len(symbol.Declarations()) != singleMember {
		return analyzer.notStructural(typeNode)
	}

	declaration := symbol.Declarations()[settings.FirstElement]

	switch declaration.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindClassDeclaration:
		return analyzer.signatureShape(typeNode, declaration)
	case shimast.KindVariableDeclaration, shimast.KindParameter, shimast.KindPropertySignature,
		shimast.KindPropertyDeclaration:
		return analyzer.variableTypeShape(typeNode, declaration)
	default:
		return analyzer.notStructural(typeNode)
	}
}

// variableTypeShape resolves typeof value for a variable, a parameter or a
// field: its written type, or the function it is made of.
func (analyzer *Analyzer) variableTypeShape(typeNode, declaration *shimast.Node) *shape {
	if declaration.Type() != nil {
		return analyzer.shapeOf(declaration.Type())
	}

	if initial := declaration.Initializer(); initial != nil && shimast.IsFunctionLike(initial) {
		return analyzer.signatureShape(typeNode, initial)
	}

	return analyzer.notStructural(typeNode)
}

// signatureShape is the shape of a function with the declaration of what it
// takes and returns.
func (analyzer *Analyzer) signatureShape(typeNode, signature *shimast.Node) *shape {
	resolved := newShape(shapeFunction, nodeText(sourceFileOf(typeNode), typeNode))
	resolved.signature = signature
	resolved.scope = analyzer.scope

	return resolved
}

// classShape is the shape of the instances of a class of the project.
func (analyzer *Analyzer) classShape(class *shimast.Node) *shape {
	symbol := class.Symbol()
	if symbol == nil || len(class.TypeParameters()) > settings.EmptyLength ||
		!analyzer.projectFiles.has(sourceFileOf(class)) {
		return unresolvedShape()
	}

	return analyzer.declaredShape(symbol, symbol.Declarations()[settings.FirstElement])
}

func positionText(position int) string { return strconv.Itoa(position) }

func isClassLike(node *shimast.Node) bool {
	return node.Kind == shimast.KindClassDeclaration || node.Kind == shimast.KindClassExpression
}

// isTypeAlias reports whether a declaration is a type alias, written in
// TypeScript or as @typedef in a comment of a JavaScript file.
func isTypeAlias(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindTypeAliasDeclaration ||
		declaration.Kind == shimast.KindJSTypeAliasDeclaration
}
