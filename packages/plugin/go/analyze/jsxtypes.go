package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// jsxNamespaceName is the namespace in which a library says what TypeScript knows of its elements
// (https://www.typescriptlang.org/docs/handbook/jsx.html).
const jsxNamespaceName = "JSX"

// jsxNamespace is the namespace JSX that counts for an element: that of the module which TypeScript
// imports for it, that of the function which makes the elements, or the global one.
func (analyzer *Analyzer) jsxNamespace(file *shimast.SourceFile, element *shimast.Node) *shimast.Symbol {
	if container := analyzer.jsxContainer(file, element); container != nil {
		found := analyzer.checker.TryGetMemberInModuleExports(jsxNamespaceName, container)
		if namespace := analyzer.withoutAlias(found); namespace != nil {
			return namespace
		}
	}

	return analyzer.checker.GetGlobalSymbol(jsxNamespaceName, shimast.SymbolFlagsNamespace, nil)
}

func (analyzer *Analyzer) jsxContainer(file *shimast.SourceFile, element *shimast.Node) *shimast.Symbol {
	if _, runtime := analyzer.program.TSProgram.GetJSXRuntimeImportSpecifier(file.PathKey()); runtime != nil {
		if imported := findModule(analyzer.program, file, runtime).file; imported != nil {
			return imported.AsNode().Symbol()
		}

		return nil
	}

	return analyzer.withoutAlias(analyzer.checker.ResolveName(
		analyzer.checker.GetJsxNamespace(element), element, shimast.SymbolFlagsNamespace, false))
}

// attributesField is the type of the field in which the object of a class component has its
// attributes, or nil when there is no such field.
func (prover *prover) attributesField(element *shimast.Node, field string) *shape {
	signature := prover.analyzer.checker.GetResolvedSignature(element)
	if field == "" || signature == nil {
		return nil
	}

	made := shimchecker.Checker_getReturnTypeOfSignature(prover.analyzer.checker, signature)

	property := prover.analyzer.checker.GetPropertyOfType(made, field)
	if property == nil || property.ValueDeclaration() == nil {
		return nil
	}

	declaration := property.ValueDeclaration()
	if declaration.Type() == nil || !isClassLike(declaration.Parent) {
		return newShape(shapeUnsupported, field)
	}

	scope, _ := prover.analyzer.scopeOfClass(element, declaration.Parent, nil)

	return prover.analyzer.shapeWithin(scope, declaration.Type())
}

// namedAttributesField is the name of this field: the one member of JSX.ElementAttributesProperty.
func (analyzer *Analyzer) namedAttributesField(file *shimast.SourceFile, element *shimast.Node) string {
	namespace := analyzer.jsxNamespace(file, element)
	if namespace == nil {
		return ""
	}

	named := analyzer.checker.TryGetMemberInModuleExports(attributesInterface, namespace)
	if named == nil {
		return ""
	}

	members := analyzer.checker.GetPropertiesOfType(
		shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, named))
	if len(members) == settings.EmptyLength {
		return ""
	}

	return members[settings.FirstElement].Name()
}

// attributeExpression is the expression that an attribute takes its value from, or nil for one that is
// true.
func attributeExpression(attribute *shimast.Node) *shimast.Node {
	if initializer := attribute.Initializer(); initializer == nil || initializer.Kind != shimast.KindJsxExpression {
		return initializer
	}

	return attribute.Initializer().Expression()
}

// attributesType is literalType for the attributes of an element.
func (prover *prover) attributesType(attributes *shimast.Node) *shape {
	made := prover.literalType(attributes)
	if made == nil || attributes.Parent.Kind != shimast.KindJsxOpeningElement {
		return made
	}

	children := childrenOfElement(attributes.Parent.Parent)
	if len(children) == settings.EmptyLength {
		return made
	}

	shown := prover.childrenType(children)
	if shown == nil {
		return nil
	}

	made.fields = replaceFields(made.fields, []*field{{
		shape: shown, name: childrenName, optional: false, readonly: false, private: false, numeric: false,
		method: false, computed: false, inferred: false,
	}})

	return made
}

// childrenType is the type of the field children, or nil.
func (prover *prover) childrenType(children []*shimast.Node) *shape {
	shown := make([]*shape, len(children))

	for index, child := range children {
		if shown[index] = prover.childType(child); shown[index] == nil {
			return nil
		}
	}

	if len(shown) == singleMember {
		return shown[settings.FirstElement]
	}

	return arrayShape(prover.analyzer.unionOf(shown))
}

func (prover *prover) childType(child *shimast.Node) *shape {
	switch {
	case isSpreadChild(child):
		return nil
	case child.Kind == shimast.KindJsxText:
		return prover.analyzer.primitiveType(prover.analyzer.checker.GetStringType())
	case child.Kind == shimast.KindJsxExpression:
		return prover.partType(child.Expression())
	default:
		return freeShape()
	}
}

// storedAttributes is stored for the attributes of an element.
func (comparison *functionComparison) storedAttributes(
	declared *shape, attributes *shimast.Node, report func(gap string, reached *shape),
) {
	comparison.storedProperties(declared, attributes, report)

	if attributes.Parent.Kind != shimast.KindJsxOpeningElement {
		return
	}

	children := childrenOfElement(attributes.Parent.Parent)
	for index, child := range children {
		if child.Kind != shimast.KindJsxExpression {
			continue
		}

		for _, asked := range childShapes(declared, len(children), index) {
			comparison.stored(asked, child.Expression(), report)
		}
	}
}

// childShapes are the types that a component asks of the child at a position.
func childShapes(declared *shape, count, index int) []*shape {
	asked := fieldsUnder(declared, childrenName)
	if count == singleMember {
		return asked
	}

	var elements []*shape
	for _, list := range asked {
		elements = append(elements, elementsAt(list, index)...)
	}

	return elements
}
