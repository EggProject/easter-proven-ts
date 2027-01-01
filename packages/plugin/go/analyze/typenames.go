package analyze

import (
	"slices"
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

	if field, found := analyzer.fieldOfValue(referencedName(typeNode)); found {
		return analyzer.narrowedAt(typeNode, field)
	}

	return analyzer.narrowedAt(typeNode, analyzer.namedValueShape(typeNode))
}

// narrowedAt is a type without the undefined and the null that TypeScript has excluded where
// typeof names the value.
func (analyzer *Analyzer) narrowedAt(typeNode *shimast.Node, declared *shape) *shape {
	types := typeParts(analyzer.checker.GetTypeAtLocation(typeNode))

	return analyzer.withoutMembers(declared, func(member *shape) bool {
		return isNullish(member) && !analyzer.agreesWithOne(member, types)
	})
}

// namedValueShape is valueTypeShape for a name that stands for no field.
func (analyzer *Analyzer) namedValueShape(typeNode *shimast.Node) *shape {
	// The value of this in a static member is the class or one that extends it.
	symbol := resolveTypeSymbol(analyzer.checker, referencedName(typeNode))
	if symbol == nil || isThisName(typeNode) || typeNode.TypeArguments() != nil {
		return analyzer.notStructural(typeNode)
	}

	// A type can have the same name as the value.
	declarations := slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(declaration *shimast.Node) bool {
		return isTypeAlias(declaration) || declaration.Kind == shimast.KindInterfaceDeclaration
	})
	if len(declarations) != singleMember {
		return analyzer.inferredTypeShape(typeNode)
	}

	declaration := declarations[settings.FirstElement]

	switch declaration.Kind {
	case shimast.KindFunctionDeclaration, shimast.KindClassDeclaration:
		return analyzer.signatureShape(typeNode, declaration)
	case shimast.KindVariableDeclaration, shimast.KindParameter, shimast.KindPropertySignature,
		shimast.KindPropertyDeclaration, shimast.KindBindingElement:
		return analyzer.variableTypeShape(typeNode, declaration)
	default:
		return analyzer.inferredTypeShape(typeNode)
	}
}

// variableTypeShape resolves typeof value for a variable, a parameter or a
// field: its written type, or the function it is made of.
func (analyzer *Analyzer) variableTypeShape(typeNode, declaration *shimast.Node) *shape {
	if declaration.Kind != shimast.KindBindingElement && declaration.Type() != nil {
		return analyzer.declaredValueShape(declaration)
	}

	if given := analyzer.declarationType(declaration); given != nil {
		return given
	}

	if initial := declaration.Initializer(); initial != nil && shimast.IsFunctionLike(initial) {
		return analyzer.signatureShape(typeNode, initial)
	}

	return analyzer.inferredTypeShape(typeNode)
}

// fieldOfValue resolves typeof box.value through the written type of box, which
// says what the type parameters of Box stand for. It is not found when box has no
// written type, or is no variable, and when the name has only one part.
func (analyzer *Analyzer) fieldOfValue(name *shimast.Node) (*shape, bool) {
	if name.Kind != shimast.KindQualifiedName {
		return nil, false
	}

	if owner, found := analyzer.typeOfValue(name.AsQualifiedName().Left); found {
		key := literalShape(javaScriptString(name.AsQualifiedName().Right.Text()))
		if field, known := analyzer.valueAt(analyzer.withoutMembers(owner, isNullish), key); known {
			return field, true
		}
	}

	if symbol := resolveTypeSymbol(analyzer.checker, name); symbol != nil && isMadeForType(symbol) {
		// The declaration can be that of another type than the field has here.
		return newShape(shapeUnsupported, nodeText(sourceFileOf(name), name)), true
	}

	return nil, false
}

// typeOfValue is the written type of the value that a name in typeof stands for.
func (analyzer *Analyzer) typeOfValue(name *shimast.Node) (*shape, bool) {
	if name.Kind == shimast.KindQualifiedName {
		return analyzer.fieldOfValue(name)
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || len(symbol.Declarations()) != singleMember {
		return nil, false
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter ||
		declaration.Type() == nil {
		return nil, false
	}

	return analyzer.declaredValueShape(declaration), true
}

// declaredValueShape is the written type of a variable, a parameter or a field,
// with the undefined that a question mark adds. A type parameter or this in the
// type of a field depends on the object, which is not known here.
func (analyzer *Analyzer) declaredValueShape(declaration *shimast.Node) *shape {
	annotation := declaration.Type()

	isField := declaration.Kind == shimast.KindPropertySignature || declaration.Kind == shimast.KindPropertyDeclaration
	if isField && (analyzer.isOpen(annotation) || analyzer.thisIn(annotation) != nil) {
		return newShape(shapeUnsupported, nodeText(sourceFileOf(annotation), annotation))
	}

	if declaration.QuestionToken() != nil {
		return analyzer.unionOf([]*shape{analyzer.shapeOf(annotation), literalShape(undefinedText)})
	}

	return analyzer.shapeOf(annotation)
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
	if class.Symbol() == nil || len(class.TypeParameters()) > settings.EmptyLength {
		return unresolvedShape()
	}

	if !analyzer.projectFiles.has(sourceFileOf(class)) {
		return analyzer.packagedClass(class)
	}

	return analyzer.shapeOfClass(class)
}

// shapeOfClass is the shape of a class that has a symbol, the same one that a type naming the
// class has.
func (analyzer *Analyzer) shapeOfClass(class *shimast.Node) *shape {
	symbol := analyzer.symbolOfClass(class)

	return analyzer.declaredShape(symbol, symbol.Declarations()[settings.FirstElement])
}

// symbolOfClass is the symbol of a class with all its declarations: declare module in another
// file adds an interface to it, which the symbol of the class itself does not have.
func (analyzer *Analyzer) symbolOfClass(class *shimast.Node) *shimast.Symbol {
	if class.Name() != nil {
		if whole := analyzer.checker.GetSymbolAtLocation(class.Name()); whole != nil {
			return whole
		}
	}

	return class.Symbol()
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
