package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// An element <Price amount={1} /> is a call of Price with one argument, the object of its attributes
// (https://www.typescriptlang.org/docs/handbook/jsx.html). Another program makes the call, later. The
// checker says which function or class it is, so no library is known here.

// childrenName is the field in which a component gets what stands between its tags.
const childrenName = "children"

// attributesInterface is the interface whose one member names the field of a class component that
// holds its attributes.
const attributesInterface = "ElementAttributesProperty"

// openingOf is the part of an element that names its component, or nil for a fragment.
func openingOf(element *shimast.Node) *shimast.Node {
	switch element.Kind {
	case shimast.KindJsxElement:
		return element.AsJsxElement().OpeningElement
	case shimast.KindJsxSelfClosingElement:
		return element
	default:
		return nil
	}
}

// isOpening reports whether a node is the part of an element that names its component.
func isOpening(node *shimast.Node) bool {
	return node.Kind == shimast.KindJsxOpeningElement || node.Kind == shimast.KindJsxSelfClosingElement
}

// jsxElement evaluates an element: its attributes have to fit what its component takes.
func (prover *prover) jsxElement(element *shimast.Node) value {
	opening := openingOf(element)
	if opening == nil {
		prover.childrenOf(element)
	} else {
		prover.receiverOf(calleeOf(opening))

		attributes := prover.value(opening.Attributes())
		prover.obligateComponent(opening, attributes)
		prover.obligateMakerArguments(element, attributes)
	}

	prover.obligateMaker(element)
	prover.runsElsewhere(unseenRun())

	return prover.opaqueOf(element, nodeText(prover.file, element))
}

// obligateComponent records the obligations of the attributes of an element. A tag that no function
// or class stands behind has no component: #36.
func (prover *prover) obligateComponent(opening *shimast.Node, attributes value) {
	name := nodeText(prover.file, opening.TagName())
	nodes, values := argumentsOf(opening), []value{attributes}

	resolved := prover.analysedCallee(opening, name)
	if resolved.declaration == nil {
		prover.obligatePossible(resolved.possible, name, nodes, values)
		prover.exposeUnanalysed(func() { prover.exposeArguments(values) })

		return
	}

	prover.exposeUnanalysed(func() {
		prover.obligateArguments(resolved.declaration, name, nodes, values)

		if resolved.declaration.Kind == shimast.KindConstructor || isClassLike(resolved.declaration) {
			prover.obligateAttributesField(opening, name, attributes)
		}
	})
}

// obligateAttributesField records that the attributes of a class component fit the field in which an
// object of the class has them. The constructor can take another type.
func (prover *prover) obligateAttributesField(opening *shimast.Node, name string, attributes value) {
	field := prover.analyzer.namedAttributesField(prover.file, opening)

	declared := prover.attributesField(opening, field)
	if declared == nil {
		return
	}

	prover.obligateShape(declared, attributes, place{
		node: opening.Attributes(), target: target(field, ofCallee+name, passesPrefix+field, equalsText),
		path: "", condition: nil, optional: false, written: false,
	})
}

// jsxAttributes is the object that a component gets: the attributes of its element, and its children.
func (prover *prover) jsxAttributes(attributes *shimast.Node) value {
	written := writtenFields{fields: nil, known: true, hides: false}

	for _, attribute := range attributes.Properties() {
		written.add(prover.jsxAttribute(attribute))
	}

	prover.addChildren(&written, attributes)
	prover.addManaged(&written, attributes)

	label := nodeText(prover.file, attributes.Parent)

	made := unknownObject(label)
	if written.known {
		made = literalObject(written.fields, label, prover.epoch)
		made.hides = written.hides
	}

	result := objectOf(made)
	if (made.hides || !written.known) && prover.analyzer.holdsReferences(attributes) {
		result.source = attributes
	}

	return result
}

// addChildren adds the field that holds what stands between the tags of an element.
func (prover *prover) addChildren(written *writtenFields, attributes *shimast.Node) {
	if attributes.Parent.Kind != shimast.KindJsxOpeningElement {
		return
	}

	if children := prover.childrenOf(attributes.Parent.Parent); children != nil {
		written.add(writes(childrenName, prover.stored(*children), true))
	}
}

// addManaged adds the fields that the component asks for and the element does not write, though
// TypeScript accepts it: then JSX.LibraryManagedAttributes says that the library adds them, and
// nothing says with which value.
func (prover *prover) addManaged(written *writtenFields, attributes *shimast.Node) {
	signature := prover.analyzer.checker.GetResolvedSignature(attributes.Parent)
	if written.hides || signature == nil || len(signature.Parameters()) == settings.EmptyLength {
		return
	}

	taken := shimchecker.Checker_getTypeOfSymbol(
		prover.analyzer.checker, signature.Parameters()[settings.FirstElement])

	for _, asked := range prover.analyzer.checker.GetPropertiesOfType(taken) {
		isWritten := slices.ContainsFunc(written.fields, func(field objectField) bool {
			return field.name == asked.Name()
		})
		if !isWritten && asked.Flags()&shimast.SymbolFlagsOptional == noFlags {
			written.add(writes(asked.Name(), unknownValue(), true))
		}
	}
}

// jsxAttribute evaluates one attribute and returns the fields it writes.
func (prover *prover) jsxAttribute(attribute *shimast.Node) writtenFields {
	if attribute.Kind == shimast.KindJsxSpreadAttribute {
		spread := prover.value(attribute.Expression())
		prover.implicitRun(attribute)

		return prover.spreadFields(spread)
	}

	written := prover.stored(prover.attributeValue(attribute))
	if isKey(attribute) {
		written = unknownValue()
	}

	return writes(attribute.Name().Text(), written, true)
}

// attributeValue is the value of an attribute: one without a value is true.
func (prover *prover) attributeValue(attribute *shimast.Node) value {
	initializer := attribute.Initializer()

	switch {
	case initializer == nil:
		return scalarValue(smt.BooleanLiteral(true))
	case initializer.Kind == shimast.KindJsxExpression:
		return prover.value(initializer.Expression())
	case initializer.Kind == shimast.KindStringLiteral:
		return prover.jsxText(initializer, initializer.Text())
	default:
		return prover.value(initializer)
	}
}

// jsxText is a text of an attribute or between tags. Each tool has rules of its own for a line break
// in it, and an & can begin the name of a character.
func (prover *prover) jsxText(node *shimast.Node, text string) value {
	if strings.ContainsAny(text, "&\r\n") {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	return scalarValue(smt.StringLiteral(text))
}

// childrenOf evaluates what stands between the tags of an element: nil for nothing, the one child, or
// a list of them.
func (prover *prover) childrenOf(element *shimast.Node) *value {
	nodes := childrenOfElement(element)
	known, parts := true, make([]arrayPart, len(nodes))

	for index, child := range nodes {
		parts[index] = arrayPart{
			spread: nil, copied: nil, value: prover.stored(prover.childValue(child)), epoch: prover.epoch,
		}
		known = known && !isSpreadChild(child)
	}

	if len(parts) == singleMember && known {
		return &parts[settings.FirstElement].value
	}

	if len(parts) == settings.EmptyLength {
		return nil
	}

	children := prover.unknownList(element)
	if known {
		children = prover.listOfParts(element, parts)
	}

	return &children
}

// childValue evaluates one child of an element.
func (prover *prover) childValue(child *shimast.Node) value {
	switch child.Kind {
	case shimast.KindJsxText:
		return prover.jsxText(child, child.AsJsxText().Text)
	case shimast.KindJsxExpression:
		return prover.value(child.Expression())
	default:
		return prover.value(child)
	}
}

// childrenOfElement are the children that an element gives to its component: no comment, and no space
// that only breaks a line.
func childrenOfElement(element *shimast.Node) []*shimast.Node {
	if element.Kind == shimast.KindJsxSelfClosingElement {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(element.Children().Nodes), func(child *shimast.Node) bool {
		return child.Kind == shimast.KindJsxExpression && child.Expression() == nil ||
			child.Kind == shimast.KindJsxText && child.AsJsxText().ContainsOnlyTriviaWhiteSpaces
	})
}

func isSpreadChild(child *shimast.Node) bool {
	return child.Kind == shimast.KindJsxExpression && child.AsJsxExpression().DotDotDotToken != nil
}
