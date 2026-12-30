package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// madeShape is the type of an expression, also where no annotation shows it: of the
// parts that a literal or a collection is made with, const all = [item]. A part that
// shows nothing is left out. It is nil when nothing shows any type.
func (analyzer *Analyzer) madeShape(expression *shimast.Node) *shape {
	if expression == nil {
		return nil
	}

	if known, found := analyzer.madeShapes[expression]; found {
		return known
	}

	// A variable can be read from itself.
	analyzer.madeShapes[expression] = nil

	made := analyzer.writtenType(expression)
	if made == nil {
		made = analyzer.shapeOfParts(skipOuter(expression))
	}

	analyzer.madeShapes[expression] = made

	return made
}

func (analyzer *Analyzer) shapeOfParts(expression *shimast.Node) *shape {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return analyzer.madeVariable(analyzer.valueSymbol(expression))
	case shimast.KindArrayLiteralExpression:
		return analyzer.madeArray(expression)
	case shimast.KindObjectLiteralExpression:
		return analyzer.madeObject(expression)
	case shimast.KindNewExpression:
		return analyzer.madeCollection(expression)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		// A part of the whole.
		return analyzer.madeShape(expression.Expression())
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return analyzer.shownOf(analyzer.madeShape(conditional.WhenTrue), analyzer.madeShape(conditional.WhenFalse))
	case shimast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()

		return analyzer.shownOf(analyzer.madeShape(binary.Left), analyzer.madeShape(binary.Right))
	default:
		return nil
	}
}

// madeVariable is the type of a variable without an annotation. A name in a pattern
// is a part of the whole.
func (analyzer *Analyzer) madeVariable(symbol *shimast.Symbol) *shape {
	around := declarationOf(symbol)
	if around == nil {
		return nil
	}

	for around.Kind == shimast.KindBindingElement {
		around = around.Parent.Parent
	}

	switch {
	case around.Kind != shimast.KindVariableDeclaration && around.Kind != shimast.KindParameter:
		return nil
	case around.Type() != nil:
		return analyzer.shapeOf(around.Type())
	case around.Initializer() != nil:
		return analyzer.madeShape(around.Initializer())
	case around.Parent.Parent != nil && around.Parent.Parent.Kind == shimast.KindForOfStatement:
		return analyzer.elementType(analyzer.madeShape(around.Parent.Parent.AsForInOrOfStatement().Expression))
	default:
		return nil
	}
}

func (analyzer *Analyzer) madeArray(literal *shimast.Node) *shape {
	elements := make([]*shape, settings.EmptyLength, len(literal.Elements()))

	for _, element := range literal.Elements() {
		if isSpread(element) {
			elements = append(elements, analyzer.elementType(analyzer.madeShape(element.Expression())))
		} else {
			elements = append(elements, analyzer.madeShape(element))
		}
	}

	if element := analyzer.shownOf(elements...); element != nil {
		return arrayShape(element)
	}

	return nil
}

func (analyzer *Analyzer) madeObject(literal *shimast.Node) *shape {
	made := newShape(shapeObject, nodeText(sourceFileOf(literal), literal))

	for _, property := range literal.Properties() {
		switch property.Kind {
		case shimast.KindSpreadAssignment:
			if spread := analyzer.madeShape(property.Expression()); spread != nil {
				made.fields = append(made.fields, spread.fields...)
			}
		case shimast.KindPropertyAssignment:
			analyzer.addMade(made, property, analyzer.madeShape(property.Initializer()))
		case shimast.KindShorthandPropertyAssignment:
			symbol := analyzer.checker.GetShorthandAssignmentValueSymbol(property)
			value := analyzer.shownOf(analyzer.bindingType(symbol), analyzer.madeVariable(symbol))
			analyzer.addMade(made, property, value)
		default:
		}
	}

	return made
}

// addMade adds the field that a property of a literal makes.
func (analyzer *Analyzer) addMade(made *shape, property *shimast.Node, value *shape) {
	name, named := analyzer.propertyName(property.Name())
	if value == nil || !named {
		return
	}

	made.fields = append(made.fields, &field{
		shape: value, name: name, optional: false, readonly: false, method: false, private: false, numeric: false,
		computed: false, inferred: false,
	})
}

// madeCollection is the type of a new Set or Map of the standard library.
func (analyzer *Analyzer) madeCollection(expression *shimast.Node) *shape {
	class := skipOuter(expression.Expression())
	if class.Kind != shimast.KindIdentifier || len(expression.Arguments()) == settings.EmptyLength ||
		!analyzer.callsStandardLibrary(expression) {
		return nil
	}

	element := analyzer.elementType(analyzer.madeShape(expression.Arguments()[settings.FirstElement]))
	if element == nil {
		return nil
	}

	switch class.Text() {
	case setTypeName:
		return newShape(shapeSet, setTypeName, element)
	case mapTypeName:
		value := analyzer.elementType(element)
		if value == nil {
			return nil
		}

		return newShape(shapeMap, mapTypeName, value, value)
	default:
		return nil
	}
}

// shownOf is the type of a value that has one of some types, as far as they are shown.
func (analyzer *Analyzer) shownOf(members ...*shape) *shape {
	var shown []*shape

	for _, member := range members {
		if member != nil && !slices.Contains(shown, member) {
			shown = append(shown, member)
		}
	}

	return analyzer.oneOf(shown)
}
