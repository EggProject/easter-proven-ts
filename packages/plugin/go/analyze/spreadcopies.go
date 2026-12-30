package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// spreadCopies are the object literals that an expression can give, while the
// type of one of their fields is worked out. The declaration of a field does not
// always say its type in a copy: in one of Box<Item> it says only Type. For a field
// that a spread copies from a readonly one, or that two spreads both have,
// TypeScript makes a symbol that belongs to no declaration, like one of a mapped
// type, and those it names can be of another type than the one that was spread.
type spreadCopies struct {
	prover *prover
	name   string
	// followed is what each expression has given. One that is still followed counts as
	// one whose object can lack the field, so state = { ...state } ends and an earlier
	// spread is never left out.
	followed map[*shimast.Node]copiedField
	// reading are the objects whose fields are being read, so that this ends too.
	reading map[*shimast.Node]bool
	// declared are the types of the field in what was spread.
	declared []*shape
}

// copiedField tells what is known of a field in an object that is copied.
type copiedField int

const (
	// fieldUnknown is a field of an object that is not followed.
	fieldUnknown copiedField = iota
	// fieldPossible is one that the object can lack.
	fieldPossible
	// fieldSure is one that the object always has.
	fieldSure
)

// spreadFieldType is the type of a field of an object that is made of spreads, or
// nil when the object, or one that it copies, is not followed.
func (prover *prover) spreadFieldType(object *shimast.Node, name string) *shape {
	copies := spreadCopies{
		prover: prover, name: name, declared: nil,
		followed: map[*shimast.Node]copiedField{}, reading: map[*shimast.Node]bool{},
	}
	if copies.follow(object) == fieldUnknown {
		return nil
	}

	return prover.analyzer.askedByAll(append(copies.declared, anythingShape()))
}

// follow adds the types of the field in an expression that makes a copy.
func (copies *spreadCopies) follow(expression *shimast.Node) copiedField {
	if outerAssertion(expression) != nil {
		return fieldUnknown
	}

	expression = skipOuter(expression)
	if known, found := copies.followed[expression]; found {
		return known
	}

	copies.followed[expression] = fieldPossible

	if expression.Kind == shimast.KindObjectLiteralExpression {
		copies.followed[expression] = copies.followLiteral(expression)
	} else {
		copies.followed[expression] = copies.followAll(copies.valuesOf(expression))
	}

	return copies.followed[expression]
}

// followAll adds the types of the field in each of the values that an expression
// can have. There is none when they are not known.
func (copies *spreadCopies) followAll(values []*shimast.Node) copiedField {
	if len(values) == settings.EmptyLength {
		return fieldUnknown
	}

	least := fieldSure
	for _, made := range values {
		least = min(least, copies.followPart(made))
	}

	return least
}

// valuesOf are the expressions that give the value of another one: of a variable
// without an annotation, of a field that an object literal writes, and of either
// side of a choice. There is none when one of them is not known.
func (copies *spreadCopies) valuesOf(expression *shimast.Node) []*shimast.Node {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return copies.valuesOfVariable(copies.prover.symbolOf(expression))
	case shimast.KindPropertyAccessExpression:
		return copies.valuesOfField(expression.Expression(), expression.Name().Text())
	case shimast.KindConditionalExpression:
		either := expression.AsConditionalExpression()

		return []*shimast.Node{either.WhenTrue, either.WhenFalse}
	default:
		return nil
	}
}

func (copies *spreadCopies) valuesOfVariable(symbol *shimast.Symbol) []*shimast.Node {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	variable := symbol.Declarations()[settings.FirstElement]
	if variable.Kind != shimast.KindVariableDeclaration || variable.Type() != nil {
		return nil
	}

	var values []*shimast.Node
	for _, stored := range copies.prover.valuesOf(variable) {
		values = append(values, expressionOf(variable, stored))
	}

	if slices.Contains(values, nil) {
		return nil
	}

	return values
}

// expressionOf is the expression that gives a variable one of its values, or nil.
func expressionOf(variable *shimast.Node, stored storedValue) *shimast.Node {
	if stored.isInitial {
		return variable.Initializer()
	}

	return stored.expression
}

// valuesOfField are the expressions that object literals write into a field. What
// is stored there later is another object, and the plugin follows objects by
// themselves.
func (copies *spreadCopies) valuesOfField(object *shimast.Node, name string) []*shimast.Node {
	object = skipOuter(object)
	if copies.reading[object] {
		return nil
	}

	copies.reading[object] = true
	defer delete(copies.reading, object)

	if object.Kind == shimast.KindObjectLiteralExpression {
		return copies.valueWritten(object, name)
	}

	var values []*shimast.Node

	for _, made := range copies.valuesOf(object) {
		written := copies.valuesOfField(made, name)
		if len(written) == settings.EmptyLength {
			return nil
		}

		values = append(values, written...)
	}

	return values
}

// valueWritten is the expression that an object literal writes into a field, or
// none when a spread behind it can write another one.
func (copies *spreadCopies) valueWritten(literal *shimast.Node, name string) []*shimast.Node {
	for _, property := range slices.Backward(literal.Properties()) {
		if property.Kind != shimast.KindPropertyAssignment {
			return nil
		}

		if written, known := copies.prover.analyzer.propertyName(property.Name()); !known {
			return nil
		} else if written == name {
			return []*shimast.Node{property.Initializer()}
		}
	}

	return nil
}

// followLiteral adds the types of the field in an object literal, from the last
// property to the first one that surely gives the field.
func (copies *spreadCopies) followLiteral(literal *shimast.Node) copiedField {
	for _, property := range slices.Backward(literal.Properties()) {
		if written := copies.followProperty(property); written != fieldPossible {
			return written
		}
	}

	return fieldPossible
}

// followProperty adds the type of the field in one property of an object literal.
func (copies *spreadCopies) followProperty(property *shimast.Node) copiedField {
	if property.Kind == shimast.KindSpreadAssignment {
		return copies.followPart(property.Expression())
	}

	// The literal writes the value itself, so no annotation says its type.
	if written, known := copies.prover.analyzer.propertyName(property.Name()); known && written == copies.name {
		return fieldSure
	}

	return fieldPossible
}

// followPart adds the type of the field in an object that is copied.
func (copies *spreadCopies) followPart(copied *shimast.Node) copiedField {
	declared := copies.prover.objectType(copied)
	if declared == nil {
		return copies.follow(copied)
	}

	least := fieldSure

	for _, member := range distributed(declared) {
		least = min(least, copies.addField(member))
	}

	return least
}

// addField adds the type of the field in one type that the copied object can have.
func (copies *spreadCopies) addField(member *shape) copiedField {
	if isNullish(member) {
		return fieldPossible
	}

	found, known := copies.prover.analyzer.valueUnder(member, copies.name)

	switch {
	case known:
		copies.declared = copies.prover.analyzer.appendAlike(copies.declared, found)
	case member.kind == shapeObject && !member.open:
		return fieldPossible
	default:
		return fieldUnknown
	}

	if slices.ContainsFunc(flattened(found), isUndefinedLiteral) {
		return fieldPossible
	}

	return fieldSure
}
