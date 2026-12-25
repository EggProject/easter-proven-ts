package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// firstEpoch is the epoch a function starts in.
const firstEpoch = 0

// assignMember stores a value in a field or an element: the declared type of
// the field, or the element type of the array, has obligations for it. A
// destructuring assignment writes every target of its pattern. Any of them can
// change a value other references see, so it starts a new epoch.
func (prover *prover) assignMember(assigned *shimast.Node, stored value) {
	switch assigned.Kind {
	case shimast.KindPropertyAccessExpression:
		prover.assignProperty(assigned, stored)
	case shimast.KindElementAccessExpression:
		prover.assignElement(assigned, stored)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		prover.assignPattern(assigned, stored)
	default:
	}

	prover.nextEpoch()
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

	element := prover.writtenElement(access.Expression, object.array)

	switch {
	case element != nil:
		prover.obligateShape(element, stored, where)
	case object.array == nil:
		prover.obligateShape(prover.declaredShapeOf(access.ArgumentExpression), stored, where)
	default:
	}
}

// writtenElement is the element type a write through an array expression
// must keep: the declared type of the binding or field the expression names
// (or the type it is asserted to), otherwise the element type of the array.
// A write through an alias whose type has no contract keeps nothing: the
// alias exposed the array, so its facts are unknown after the write. It
// returns nil when nothing is to be kept, also when the handle is nil, for a
// value the prover does not follow, and no declaration tells the type.
func (prover *prover) writtenElement(expression *shimast.Node, handle *arrayHandle) *shape {
	declared := prover.declaredTypeOf(expression)
	if declared == nil {
		if handle == nil || handle.identity.exposedSince != notExposed {
			return nil
		}

		return handle.element
	}

	inner, _ := optionalInner(declared)
	if inner.kind == shapeArray {
		return inner.element()
	}

	return prover.analyzer.commonElement(inner)
}

// commonElement is the element type that all arrays of an intersection have, or
// nil for any other shape.
func (analyzer *Analyzer) commonElement(declared *shape) *shape {
	if declared.kind != shapeIntersection {
		return nil
	}

	elements := make([]*shape, settings.EmptyLength, len(declared.members))

	for _, member := range declared.members {
		if member.kind != shapeArray {
			return nil
		}

		elements = append(elements, member.element())
	}

	return analyzer.intersectionOf(elements)
}

// declaredTypeOf is the declared type of an expression that names a binding
// or a field, or is asserted to a type; nil for any other expression.
func (prover *prover) declaredTypeOf(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return prover.analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)
	switch expression.Kind {
	case shimast.KindIdentifier:
		return prover.declaredBinding(expression)
	case shimast.KindPropertyAccessExpression:
		if declared := prover.declaredShapeOf(expression.Name()); declared.kind != shapeAnything {
			return declared
		}
	default:
	}

	return nil
}

// declaredBinding is the declared type of the binding an identifier names,
// or nil.
func (prover *prover) declaredBinding(identifier *shimast.Node) *shape {
	symbol := prover.symbolOf(identifier)
	if symbol == nil {
		return nil
	}

	return prover.declared[symbol]
}

// assignPattern writes every target of a destructuring assignment. A target
// that a field of a known object is written to gets that field, and a target for
// a part of split gets the part; any other one gets an unknown value of its type.
func (prover *prover) assignPattern(pattern *shimast.Node, stored value) {
	position := settings.FirstElement

	pattern.ForEachChild(func(part *shimast.Node) bool {
		taken, known := prover.takenValue(part, position, stored)
		position++

		forEachTarget(part, func(target *shimast.Node) {
			written := taken
			if !known {
				written = prover.destructured(target, stored)
			}

			prover.assign(target, written)
		})

		return false
	})
}

// takenValue is the value a part of an assignment pattern takes from the value
// on the right of the assignment, and false when the prover does not follow it:
// for a default, a rest or a pattern inside the pattern.
func (prover *prover) takenValue(part *shimast.Node, position int, stored value) (value, bool) {
	written, isTarget := patternTargetOf(part)
	if !isTarget {
		return unknownValue(), false
	}

	if part.Parent.Kind == shimast.KindArrayLiteralExpression {
		return prover.takenPart(stored, position, written.target)
	}

	name, named := literalPropertyName(written.property)
	if !named || stored.object == nil {
		return unknownValue(), false
	}

	return prover.readField(stored.object, name, written.target), true
}

// patternTarget is what a part of an assignment pattern writes: the variable,
// field or element, and the name of the property it takes in an object pattern.
type patternTarget struct {
	target   *shimast.Node
	property *shimast.Node
}

// patternTargetOf returns the target of a part of an assignment pattern, or
// false for a default, a rest and a pattern inside the pattern.
func patternTargetOf(part *shimast.Node) (patternTarget, bool) {
	written := patternTarget{target: part, property: part}

	switch part.Kind {
	case shimast.KindPropertyAssignment:
		written = patternTarget{target: part.Initializer(), property: part.Name()}
	case shimast.KindShorthandPropertyAssignment:
		written = patternTarget{target: part.Name(), property: part.Name()}

		if part.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil {
			return written, false
		}
	default:
	}

	switch skipOuter(written.target).Kind {
	case shimast.KindIdentifier, shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return written, true
	default:
		return written, false
	}
}

// takenPart is the element an array pattern takes from the result of split, which
// is undefined for a position behind the last part.
func (prover *prover) takenPart(stored value, position int, target *shimast.Node) (value, bool) {
	if stored.array == nil || stored.array.split == nil {
		return unknownValue(), false
	}

	return prover.indexRead(stored.array, position, target), true
}

// declaredShapeOf is the declared type of the field a name refers to, or a
// shape without checks.
func (prover *prover) declaredShapeOf(name *shimast.Node) *shape {
	symbol := prover.symbolOf(name)
	if symbol == nil {
		return anythingShape()
	}

	// A field of an intersection has the types of all its declarations.
	var declared []*shape

	for _, declaration := range symbol.Declarations() {
		if declaresField(declaration) && declaration.Type() != nil {
			declared = prover.analyzer.appendAlike(declared, prover.fieldTypeAt(name, declaration.Type()))
		}
	}

	if len(declared) == settings.EmptyLength {
		return anythingShape()
	}

	return prover.analyzer.intersectionOf(declared)
}

// declaresField reports whether a declaration makes a field: a parameter of a
// constructor can be one too.
func declaresField(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindPropertySignature ||
		declaration.Kind == shimast.KindPropertyDeclaration || declaration.Kind == shimast.KindParameter
}

// The array methods that add elements to an array.
const (
	pushMethod    = "push"
	unshiftMethod = "unshift"
	fillMethod    = "fill"
	spliceMethod  = "splice"
)

// arrayChangeArguments are the methods that add elements to an array, and
// the first argument that is an element.
func arrayChangeArguments() map[string]int {
	const firstInsertedBySplice = 2

	return map[string]int{
		pushMethod:    settings.FirstElement,
		unshiftMethod: settings.FirstElement,
		fillMethod:    settings.FirstElement,
		spliceMethod:  firstInsertedBySplice,
	}
}

// changedElement is the element type the elements a method call adds to its
// receiver must keep, or nil when the receiver is no array or the type has no
// conditions.
func (prover *prover) changedElement(callee *shimast.Node, receiver value) *shape {
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	element := prover.writtenElement(callee.Expression(), receiver.array)
	if element == nil || !prover.analyzer.hasConditions(element) {
		return nil
	}

	return element
}

// obligateArrayChange records that every element push, unshift, splice or
// fill adds to an array with a declared element type satisfies it.
func (prover *prover) obligateArrayChange(node, callee *shimast.Node, receiver value, arguments []value) {
	element := prover.changedElement(callee, receiver)
	if element == nil {
		return
	}

	method := callee.AsPropertyAccessExpression().Name().Text()

	first, found := arrayChangeArguments()[method]
	if !found {
		return
	}

	if method == fillMethod {
		arguments = arguments[:min(len(arguments), singleArgument)]
	}

	calleeName := nodeText(prover.file, callee)

	for index := first; index < len(arguments); index++ {
		argumentNode := node.Arguments()[index]
		position := "items[" + strconv.Itoa(index-first) + "]"
		where := place{
			node:      argumentNode,
			target:    target(argumentPrefix+position, ofCallee+calleeName, passesPrefix+position, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
		}

		if argumentNode.Kind == shimast.KindSpreadElement {
			prover.obligateUnknown(
				element,
				where,
				"the elements of "+nodeText(prover.file, argumentNode),
			)

			continue
		}

		prover.obligateShape(element, arguments[index], where)
	}
}

// isUndefinedIdentifier reports whether an identifier is the global undefined.
func (prover *prover) isUndefinedIdentifier(identifier *shimast.Node) bool {
	if identifier.Text() != undefinedText {
		return false
	}

	symbol := prover.symbolOf(identifier)

	return symbol == nil || len(symbol.Declarations()) == settings.EmptyLength
}
