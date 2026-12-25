package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// firstEpoch is the epoch a function starts in.
const firstEpoch = 0

// startEpoch starts a new epoch: what is known about fields and elements that
// can be written holds only in the epoch it was read in.
func (prover *prover) startEpoch() {
	prover.latestEpoch++
	prover.epoch = prover.latestEpoch
}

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

	prover.startEpoch()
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
		written:   object.array == nil,
	}

	name := assigned.AsPropertyAccessExpression().Name()
	if name.Text() == lengthProperty && object.array != nil {
		prover.assignLength(object.array, where)

		return
	}

	for _, declared := range prover.namedTypes(assigned) {
		prover.heldByWeaker(declared, stored, identityOf(object))
		prover.obligateShape(declared, stored, where)
	}
}

// namedTypes are the declared types of the value that object.name can write.
func (prover *prover) namedTypes(assigned *shimast.Node) []*shape {
	name := assigned.Name()

	symbol := prover.symbolOf(name)
	if symbol == nil || !all(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind != shimast.KindIndexSignature
	}) {
		// The name is a key of a Record or an index signature.
		keyed := prover.analyzer.typesUnderNames(assigned.Expression(), []string{name.Text()})
		if len(keyed) > settings.EmptyLength {
			return keyed
		}
	}

	return []*shape{prover.declaredShapeOf(name)}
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
		written:   false,
	}

	switch {
	case object.array != nil:
		if element := prover.writtenElement(access.Expression, object.array); element != nil {
			prover.heldByWeaker(element, stored, object.array.identity)
			prover.obligateShape(element, stored, where)
		}
	default:
		prover.exposeUntyped(access.Expression, object)
		prover.assignKeyed(access, object, stored, where)
	}
}

// assignKeyed stores a value in every field that object[key] can name.
func (prover *prover) assignKeyed(
	access *shimast.ElementAccessExpression, object, stored value, where place,
) {
	for _, declared := range prover.keyedTypes(access) {
		if stored.source != nil && prover.keepsWritten(declared, stored.source, stored) {
			continue
		}

		prover.heldByWeaker(declared, stored, identityOf(object))
		prover.obligateShape(declared, stored, where)
	}
}

// exposeUntyped ends the facts of every object that a changed list can be: the
// prover does not analyse the list, and no annotation shows what its elements
// have to satisfy.
func (prover *prover) exposeUntyped(list *shimast.Node, changed value) {
	if !changed.isKnown() && prover.analyzer.isArrayLikeNode(list) && prover.analyzer.writtenType(list) == nil {
		prover.exposeSourceTo(anythingShape(), list)
	}
}

// writtenElement is the element type a write through an array expression
// must keep: the declared type of the binding or field the expression names
// (or the type it is asserted to), otherwise the element type of the array.
// A write through an alias whose type has no contract keeps nothing: the
// alias exposed the array, so its facts are unknown after the write. It
// returns nil when nothing is to be kept.
func (prover *prover) writtenElement(expression *shimast.Node, handle *arrayHandle) *shape {
	declared := prover.declaredTypeOf(expression)
	if declared == nil {
		if handle.identity.exposedSince != notExposed {
			return nil
		}

		return handle.element
	}

	if inner, _ := optionalInner(declared); inner.kind == shapeArray {
		return inner.element()
	}

	return nil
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

// assignPattern gives every target of a destructuring assignment an unknown
// value: a target of a type with conditions needs a proof that it cannot have.
func (prover *prover) assignPattern(pattern *shimast.Node) {
	if pattern.Kind == shimast.KindArrayLiteralExpression {
		for _, element := range pattern.Elements() {
			prover.assignPart(element)
		}

		return
	}

	for _, property := range pattern.Properties() {
		prover.assignPropertyPart(property)
	}
}

// assignPropertyPart does it for the target of one property.
func (prover *prover) assignPropertyPart(property *shimast.Node) {
	switch property.Kind {
	case shimast.KindShorthandPropertyAssignment:
		prover.standsIn(property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer)
		prover.assignPart(property.Name())
	case shimast.KindPropertyAssignment:
		if name := property.Name(); name.Kind == shimast.KindComputedPropertyName {
			prover.value(name.Expression())
		}

		prover.assignPart(property.Initializer())
	default:
		prover.assignPart(property.Expression())
	}
}

// assignPart does it for one target: a pattern itself, a rest element or a
// target with a default value.
func (prover *prover) assignPart(target *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindOmittedExpression:
	case shimast.KindIdentifier:
		prover.assign(target, prover.opaqueOf(target, target.Text()+" (destructured)"))
	case shimast.KindSpreadElement:
		prover.assignPart(target.Expression())
	case shimast.KindBinaryExpression:
		prover.standsIn(target.AsBinaryExpression().Right)
		prover.assignPart(target.AsBinaryExpression().Left)
	default:
		prover.assignMember(target, unknownValue())
	}
}

// standsIn evaluates the default value of a target, which runs or not.
func (prover *prover) standsIn(standard *shimast.Node) {
	if standard == nil {
		return
	}

	prover.value(standard)
	prover.havoc(standard, "assigned in a default value, which can be left out")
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
// conditions. The declared type shows it for one of two arrays that a condition
// chooses.
func (prover *prover) changedElement(callee *shimast.Node, receiver value) *shape {
	var element *shape

	switch {
	case receiver.array != nil:
		element = prover.writtenElement(callee.Expression(), receiver.array)
	case prover.analyzer.isArrayLikeNode(callee.Expression()):
		element = prover.analyzer.elementType(prover.analyzer.writtenType(callee.Expression()))
	default:
	}

	if element == nil || !prover.analyzer.hasConditions(element) {
		return nil
	}

	return element
}

// obligateArrayChange records that every element push, unshift, splice or
// fill adds to an array with a declared element type satisfies it.
func (prover *prover) obligateArrayChange(node, callee *shimast.Node, receiver value, arguments []value) {
	if !isMemberAccess(callee) {
		return
	}

	added := prover.addedArguments(node, callee)
	if added.first < added.end {
		prover.exposeUntyped(callee.Expression(), receiver)
	}

	element := prover.changedElement(callee, receiver)
	if element == nil {
		return
	}

	calleeName := nodeText(prover.file, callee)

	for index := added.first; index < added.end; index++ {
		argumentNode := node.Arguments()[index]
		position := "items[" + strconv.Itoa(index-added.first) + "]"
		where := place{
			node:      argumentNode,
			target:    target("argument "+position, " of "+calleeName, "passes "+position, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   receiver.array == nil,
		}

		if receiver.array != nil || !prover.keepsWritten(element, argumentNode, arguments[index]) {
			prover.obligateAdded(element, receiver, arguments[index], where)
		}
	}
}

// obligateAdded records that an argument, or every element of a spread one,
// satisfies the element type of the array it is added to.
func (prover *prover) obligateAdded(element *shape, receiver, argument value, where place) {
	if where.node.Kind == shimast.KindSpreadElement {
		prover.obligateUnknown(element, where, "the elements of "+nodeText(prover.file, where.node))

		return
	}

	prover.heldByWeaker(element, argument, identityOf(receiver))
	prover.obligateShape(element, argument, where)
}

// keepsWritten reports whether the type of an argument that the prover does not
// know, or of the elements of a spread one, asks for all that another type does.
// A function captures names whose values the prover does not know, but their
// types still hold.
func (prover *prover) keepsWritten(declared *shape, expression *shimast.Node, argument value) bool {
	var written *shape

	switch {
	case expression.Kind == shimast.KindSpreadElement:
		written = prover.analyzer.spreadType(expression.Expression())
	case !argument.isKnown():
		written = prover.analyzer.writtenType(expression)
	default:
	}

	return written != nil && prover.analyzer.fulfils(written, declared, map[shapePair]bool{})
}

// fulfils reports whether every value of a written type has all that another
// type asks for. Unlike in preserves, a readonly field has to have the
// condition: the value that is read counts, and not what can be written.
func (analyzer *Analyzer) fulfils(written, declared *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: written, source: declared}
	if written == declared || !analyzer.hasConditions(declared) || seen[pair] {
		return true
	}

	seen[pair] = true

	inner, _ := optionalInner(written)
	asked, _ := optionalInner(declared)

	if inner.kind == shapeUnion {
		return all(inner.members, func(member *shape) bool { return analyzer.fulfils(member, asked, seen) })
	}

	if inner.kind != asked.kind {
		return false
	}

	switch asked.kind {
	case shapeObject:
		return analyzer.fulfilsFields(inner, asked, seen)
	case shapeArray:
		return analyzer.fulfils(inner.element(), asked.element(), seen)
	case shapeScalar:
		return sameContract(inner, asked)
	default:
		return false
	}
}

func (analyzer *Analyzer) fulfilsFields(written, declared *shape, seen map[shapePair]bool) bool {
	return all(declared.fields, func(asked *field) bool {
		found, isField := written.field(asked.name)

		return !analyzer.hasConditions(asked.shape) || isField && analyzer.fulfils(found.shape, asked.shape, seen)
	})
}

// argumentRange are the arguments of a call from first to the one before end.
type argumentRange struct {
	first int
	end   int
}

// addedArguments are the arguments that a method adds to its array.
func (prover *prover) addedArguments(node, callee *shimast.Node) argumentRange {
	end := len(node.Arguments())

	method, known := prover.analyzer.accessedName(callee)
	if !known {
		// Any of the methods that add elements can have the name.
		return argumentRange{first: settings.FirstElement, end: end}
	}

	first, found := arrayChangeArguments()[method]
	if !found {
		return argumentRange{first: end, end: end}
	}

	if method == fillMethod {
		end = min(end, singleArgument)
	}

	if spread := slices.IndexFunc(node.Arguments(), isSpread); spread >= settings.FirstElement {
		// The elements of a spread argument have positions that are not known.
		first = min(first, spread)
	}

	return argumentRange{first: first, end: end}
}

// isUndefinedIdentifier reports whether an identifier is the global undefined.
func (prover *prover) isUndefinedIdentifier(identifier *shimast.Node) bool {
	if identifier.Text() != undefinedText {
		return false
	}

	symbol := prover.symbolOf(identifier)

	return symbol == nil || len(symbol.Declarations()) == settings.EmptyLength
}
