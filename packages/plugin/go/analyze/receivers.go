package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The declaration of a field or a method of a generic type names type
// parameters. What they stand for is known only from the type of the object
// that the field is written to or the method is called on: value of a
// Box<PositiveNumber> is a PositiveNumber.

// fieldTypeAt is the type of a field where it is accessed, from the annotation
// in its declaration.
func (prover *prover) fieldTypeAt(name, annotation *shimast.Node) *shape {
	if prover.analyzer.isOpen(annotation) && isMemberAccess(name.Parent) {
		if declared := prover.memberOf(prover.objectType(name.Parent.Expression()), name.Text()); declared != nil {
			return declared
		}
	}

	return prover.analyzer.shapeOf(annotation)
}

func isMemberAccess(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression || node.Kind == shimast.KindElementAccessExpression
}

// methodScope is what the type parameters around a method stand for at a call
// of it, or nil when the type of the object does not tell.
func (prover *prover) methodScope(call, callee *shimast.Node) *typeScope {
	accessed := skipOuter(call.Expression())
	if accessed.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	method := prover.memberOf(prover.objectType(accessed.Expression()), accessed.Name().Text())
	if method == nil || method.kind != shapeFunction {
		return nil
	}

	for _, overload := range append(slices.Clone(method.members), method) {
		if overload.signature == callee {
			return overload.scope
		}
	}

	return nil
}

// memberOf is the type of a field of an object type, or nil. A field that each
// member of a union has is of all their types when it is written.
func (prover *prover) memberOf(container *shape, name string) *shape {
	if container == nil {
		return nil
	}

	var declared []*shape

	for _, member := range distributed(container) {
		if isNullish(member) {
			continue
		}

		found, known := prover.analyzer.fieldUnder(member, name)
		if !known {
			return nil
		}

		declared = prover.analyzer.appendAlike(declared, found)
	}

	if len(declared) == settings.EmptyLength {
		return nil
	}

	return prover.analyzer.intersectionOf(declared)
}

// objectType is the declared type of an expression whose fields are accessed,
// or nil when no declaration tells it.
func (prover *prover) objectType(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return prover.analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		return prover.variableType(prover.symbolOf(expression))
	case shimast.KindPropertyAccessExpression:
		return prover.memberOf(prover.objectType(expression.Expression()), expression.Name().Text())
	case shimast.KindElementAccessExpression:
		if container := prover.objectType(expression.Expression()); container != nil && container.kind == shapeArray {
			return container.element()
		}
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return prover.resultType(expression)
	default:
	}

	return nil
}

// variableType is the declared type of a variable, or the type of what it is
// made of.
func (prover *prover) variableType(symbol *shimast.Symbol) *shape {
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	declaration := symbol.Declarations()[settings.FirstElement]
	if declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter {
		return nil
	}

	if declaration.Type() != nil {
		return prover.analyzer.shapeOf(declaration.Type())
	}

	if declaration.Initializer() == nil {
		return nil
	}

	return prover.resultType(skipOuter(declaration.Initializer()))
}

// resultType is the declared type of what a call returns or new makes, or nil
// for any other expression, and when it depends on type arguments that are not
// written.
func (prover *prover) resultType(call *shimast.Node) *shape {
	switch call.Kind {
	case shimast.KindNewExpression:
		return prover.instanceType(call)
	case shimast.KindCallExpression:
		return prover.returnedType(call)
	default:
		return nil
	}
}

// instanceType is the type of what new Box<Item>() makes.
func (prover *prover) instanceType(call *shimast.Node) *shape {
	symbol := prover.symbolOf(skipOuter(call.Expression()))
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		len(call.TypeArguments()) == settings.EmptyLength {
		return nil
	}

	class := symbol.Declarations()[settings.FirstElement]
	if !isClassLike(class) {
		return nil
	}

	return prover.analyzer.usedShape(call, symbol, class)
}

func (prover *prover) returnedType(call *shimast.Node) *shape {
	signature := prover.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || signature.Declaration().Type() == nil ||
		prover.analyzer.isOpen(signature.Declaration().Type()) {
		return nil
	}

	return prover.analyzer.shapeOf(signature.Declaration().Type())
}
