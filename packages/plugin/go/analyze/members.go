package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// firstEpoch is the epoch a function starts in.
const firstEpoch = 0

// assignMember stores a value in a field or an element: the declared type of
// the field, or the element type of the array, has obligations for it. A
// destructuring assignment makes its names unknown. Any of them can change a
// value other references see, so it starts a new epoch.
func (prover *prover) assignMember(assigned *shimast.Node, stored value) {
	switch assigned.Kind {
	case shimast.KindPropertyAccessExpression:
		prover.assignProperty(assigned, stored)
	case shimast.KindElementAccessExpression:
		prover.assignElement(assigned, stored)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		prover.assignPattern(assigned)
	default:
	}

	prover.epoch++
}

// assignProperty stores a value in object.name.
func (prover *prover) assignProperty(assigned *shimast.Node, stored value) {
	object := prover.value(assigned.Expression())
	text := nodeText(prover.file, assigned)
	where := place{
		node:      assigned.Parent,
		target:    target("value assigned to "+text, "", storesText+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
	}

	name := assigned.AsPropertyAccessExpression().Name()
	if name.Text() == lengthProperty && object.array != nil {
		prover.assignLength(object.array, where)

		return
	}

	prover.obligateShape(prover.declaredShapeOf(name), stored, where)
}

// assignLength stores a new length: a longer length leaves holes, which are
// undefined, so it is not proven for an array whose elements have conditions.
func (prover *prover) assignLength(handle *arrayHandle, where place) {
	if handle.element == nil || !prover.analyzer.hasConditions(handle.element) {
		return
	}

	prover.obligateUnknown(handle.element, where, "the holes a longer length leaves in "+handle.label)
}

// assignElement stores a value in values[index] or object["name"].
func (prover *prover) assignElement(assigned *shimast.Node, stored value) {
	access := assigned.AsElementAccessExpression()
	object := prover.value(access.Expression)
	prover.value(access.ArgumentExpression)

	text := nodeText(prover.file, assigned)
	where := place{
		node:      assigned.Parent,
		target:    target("value assigned to "+text, "", storesText+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
	}

	switch {
	case object.array != nil && object.array.element != nil:
		prover.obligateShape(object.array.element, stored, where)
	case object.array == nil:
		prover.obligateShape(prover.declaredShapeOf(access.ArgumentExpression), stored, where)
	default:
	}
}

// assignPattern makes every name a destructuring assignment writes unknown.
func (prover *prover) assignPattern(pattern *shimast.Node) {
	pattern.ForEachChild(func(child *shimast.Node) bool {
		target := skipOuter(child)
		switch target.Kind {
		case shimast.KindIdentifier:
			prover.assign(target, prover.opaqueOf(target, target.Text()+" (destructured)"))
		case shimast.KindShorthandPropertyAssignment:
			prover.assign(target.Name(), prover.opaqueOf(target.Name(), target.Name().Text()+" (destructured)"))
		case shimast.KindPropertyAssignment, shimast.KindSpreadElement, shimast.KindSpreadAssignment:
			prover.assignPattern(target)
		default:
			prover.assignMember(target, unknownValue())
		}

		return false
	})
}

// declaredShapeOf is the declared type of the field a name refers to, or a
// shape without checks.
func (prover *prover) declaredShapeOf(name *shimast.Node) *shape {
	symbol := prover.symbolOf(name)
	if symbol == nil {
		return anythingShape()
	}

	for _, declaration := range symbol.Declarations() {
		switch declaration.Kind {
		case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindParameter:
			if declaration.Type() != nil {
				return prover.analyzer.shapeOf(declaration.Type())
			}
		default:
		}
	}

	return anythingShape()
}

// arrayChangeArguments are the methods that add elements to an array, and
// the first argument that is an element.
func arrayChangeArguments() map[string]int {
	const firstInsertedBySplice = 2

	return map[string]int{
		"push":    firstElement,
		"unshift": firstElement,
		"fill":    firstElement,
		"splice":  firstInsertedBySplice,
	}
}

// obligateArrayChange records that every element push, unshift, splice or
// fill adds to an array with a declared element type satisfies it.
func (prover *prover) obligateArrayChange(node, callee *shimast.Node, receiver value, arguments []value) {
	if receiver.array == nil || receiver.array.element == nil || callee.Kind != shimast.KindPropertyAccessExpression ||
		!prover.analyzer.hasConditions(receiver.array.element) {
		return
	}

	method := callee.AsPropertyAccessExpression().Name().Text()

	first, found := arrayChangeArguments()[method]
	if !found {
		return
	}

	if method == "fill" {
		arguments = arguments[:min(len(arguments), singleArgument)]
	}

	calleeName := nodeText(prover.file, callee)

	for index := first; index < len(arguments); index++ {
		argumentNode := node.Arguments()[index]
		position := "items[" + strconv.Itoa(index-first) + "]"
		where := place{
			node:      argumentNode,
			target:    target("argument "+position, " of "+calleeName, "passes "+position, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
		}

		if argumentNode.Kind == shimast.KindSpreadElement {
			prover.obligateUnknown(
				receiver.array.element,
				where,
				"the elements of "+nodeText(prover.file, argumentNode),
			)

			continue
		}

		prover.obligateShape(receiver.array.element, arguments[index], where)
	}
}

// isUndefinedIdentifier reports whether an identifier is the global undefined.
func (prover *prover) isUndefinedIdentifier(identifier *shimast.Node) bool {
	if identifier.Text() != undefinedText {
		return false
	}

	symbol := prover.symbolOf(identifier)

	return symbol == nil || len(symbol.Declarations()) == emptyLength
}
