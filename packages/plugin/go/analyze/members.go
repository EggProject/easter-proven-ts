package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// firstEpoch is the epoch a function starts in.
const firstEpoch = 0

// assignMember stores a value in a field or an element: the declared type of
// the field, or the element type of the array, has obligations for it. A
// destructuring assignment writes every target of its pattern. A write can
// change a value other references see, so it starts a new epoch.
func (prover *prover) assignMember(assigned *shimast.Node, given, stored value) {
	if isMemberAccess(assigned) {
		if _, isEvaluated := prover.targets[assigned.Expression()]; !isEvaluated {
			defer prover.forgetTarget(prover.evaluateTarget(assigned))
		}
	}

	record := func(int) {}

	switch assigned.Kind {
	case shimast.KindPropertyAccessExpression:
		record = prover.writeOf(assigned, stored)
		prover.assignProperty(assigned, given)
		prover.forgetsOutside(assigned)
	case shimast.KindElementAccessExpression:
		record = prover.writeOf(assigned, stored)
		prover.assignElement(assigned, given)
		prover.forgetsOutside(assigned)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		prover.patternRun(assigned)
		prover.assignPattern(assigned, stored)
		prover.patternRun(assigned)

		// Each member in the pattern was a write of its own.
		return
	default:
	}

	before := prover.epoch
	prover.nextOwnEpoch()
	record(before)
	prover.keepsParts(before, assigned, stored)
	prover.writePart(assigned, stored)
}

// isDeleted reports whether a member is taken out of its object. TypeScript allows it only for one
// that can be missing (TS2790).
func isDeleted(member *shimast.Node) bool { return member.Parent.Kind == shimast.KindDeleteExpression }

// assignProperty stores a value in object.name.
func (prover *prover) assignProperty(assigned *shimast.Node, stored value) {
	object := prover.value(assigned.Expression())
	text := nodeText(prover.file, assigned)
	name := assigned.AsPropertyAccessExpression().Name()
	where := place{
		node:      assigned.Parent,
		target:    target("value assigned to "+text, "", storesText+text, equalsText),
		path:      "",
		condition: nil,
		optional:  isDeleted(assigned),
		written:   object.array == nil,
	}

	if name.Text() == lengthProperty && object.array != nil {
		prover.assignLength(object.array, where)

		return
	}

	prover.exposeWrittenHolders(assigned.Expression(), object)

	// The name can be a key of an index signature, too.
	written := append(prover.askedOfField(name, prover.symbolOf(name), name.Text()),
		valuesUnder(prover.indexedContainer(assigned.Expression()), nameSet{name.Text(): true})...)

	prover.obligateStronger(assigned, written, where)

	for _, declared := range written {
		prover.storeUnder(declared, object, stored, where)
	}

	for _, asked := range prover.askedByObject(assigned.Expression(), object, nameSet{name.Text(): true}) {
		prover.storeUnder(asked.shape, object, stored, where.at("", nil, asked.optional))
	}
}

// storeUnder stores a value in a part of an object that has a declared type.
func (prover *prover) storeUnder(declared *shape, object, stored value, where place) {
	prover.heldByWeaker(declared, stored, identityOf(object))
	prover.obligateShape(declared, stored, where)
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
		optional:  isDeleted(assigned),
		written:   false,
	}

	switch {
	case object.array != nil:
		if prover.analyzer.canNameLength(access.ArgumentExpression) {
			prover.assignLength(object.array, where)
		}

		names, _ := prover.analyzer.namesOfKey(access.ArgumentExpression)
		if element := prover.writtenElement(access.Expression, object.array, names); element != nil {
			prover.obligateStronger(assigned, []*shape{element}, where)
			prover.heldByWeaker(element, stored, object.array.identity)
			prover.obligateShape(element, stored, where)
		}
	default:
		prover.exposeWrittenHolders(access.Expression, object)
		prover.assignKeyed(access, object, stored, where)
	}
}

// assignKeyed stores a value in every field that object[key] can name.
func (prover *prover) assignKeyed(
	access *shimast.ElementAccessExpression, object, stored value, where place,
) {
	names, _ := prover.analyzer.namesOfKey(access.ArgumentExpression)
	where.written = true

	written := prover.keyedTypes(access)
	prover.obligateStronger(access.AsNode(), written, where)

	for _, declared := range written {
		prover.storeUnder(declared, object, stored, where)
	}

	for _, asked := range prover.askedByObject(access.Expression, object, names) {
		prover.storeUnder(asked.shape, object, stored, where.at("", nil, asked.optional))
	}
}

// exposeUntyped ends the facts of every object that a changed list can be: the
// prover does not analyse the list, and no annotation shows what its elements
// have to satisfy.
func (prover *prover) exposeUntyped(list *shimast.Node, changed value) {
	if !changed.isKnown() && prover.analyzer.isArrayLikeNode(list) && prover.changedType(list) == nil {
		prover.exposeSourceTo(anythingShape(), list)
	}
}

// writtenElement is the element type a write through an array expression
// must keep: the declared type of the binding or field the expression names
// (or the type it is asserted to), otherwise the element type of the array.
// A write through an alias whose type has no contract keeps nothing: the
// alias exposed the array, so its facts are unknown after the write. It
// returns nil when nothing is to be kept.
//
// The names are those of the positions that are written, or nil when they are not known.
func (prover *prover) writtenElement(expression *shimast.Node, handle *arrayHandle, names nameSet) *shape {
	if prover.isUnknownResult(expression) {
		return newShape(shapeUnsupported, nodeText(prover.file, expression))
	}

	declared := prover.objectType(expression)
	if declared == nil || declared.unresolved {
		declared = prover.declaredTypeOf(expression)
	}

	if declared == nil {
		if handle.identity.exposedSince != notExposed {
			return nil
		}

		return handle.element
	}

	return prover.analyzer.withOwnElement(prover.analyzer.elementWritten(declared, names), handle.element)
}

// withOwnElement is what an element that is written has to be when the array has another name
// whose type asks for more.
func (analyzer *Analyzer) withOwnElement(written, own *shape) *shape {
	if own == nil || written == nil || analyzer.preserves(written, own) {
		return written
	}

	return analyzer.intersectionOf([]*shape{written, own})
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
		declared := prover.declaredShapeOf(expression.Name())
		if declared.kind != shapeAnything {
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

// declaredOf is the type a variable is declared with, or nil. The prover has met the
// declaration of a variable of its own scope; the type of any other one, which a function
// around it, the file, a namespace or declare global has, stands in the declaration.
func (prover *prover) declaredOf(symbol *shimast.Symbol) *shape {
	if declared, found := prover.declared[symbol]; found {
		return declared
	}

	for _, declaration := range symbol.Declarations() {
		if declared := prover.analyzer.declaredVariable(declaration); declared != nil {
			return declared
		}
	}

	return nil
}

// declaredVariable is the type that the declaration of a variable or a parameter gives it,
// also through the pattern in which its name stands, or nil.
func (analyzer *Analyzer) declaredVariable(declaration *shimast.Node) *shape {
	switch declaration.Kind {
	case shimast.KindVariableDeclaration:
		return analyzer.annotatedShape(declaration)
	case shimast.KindParameter:
		declared := analyzer.annotatedShape(declaration)
		if declared != nil && declaration.QuestionToken() != nil {
			return optionalShape(declared)
		}

		return declared
	case shimast.KindBindingElement:
		return analyzer.declaredInPattern(declaration)
	default:
	}

	return nil
}

// annotatedShape is the type that is written at a declaration, or nil.
func (analyzer *Analyzer) annotatedShape(declaration *shimast.Node) *shape {
	if declaration.Type() == nil {
		return nil
	}

	return analyzer.shapeOf(declaration.Type())
}

// declaredInPattern is the type that the annotation of a whole pattern gives one of its
// names, or nil when it has none.
func (analyzer *Analyzer) declaredInPattern(element *shimast.Node) *shape {
	whole := element
	for whole.Kind == shimast.KindBindingElement {
		whole = whole.Parent.Parent
	}

	if whole.Type() == nil {
		return nil
	}

	names, _ := analyzer.patternNames(whole.Name(), analyzer.shapeOf(whole.Type()))
	for _, bound := range names {
		if bound.name != element.Name() {
			continue
		}

		if bound.isMissable {
			return optionalShape(bound.declared)
		}

		return bound.declared
	}

	return nil
}

// assignPattern writes every target of a destructuring assignment. A target
// that a field of a known object is written to gets that field, and a target for
// a part of split gets the part; any other one gets an unknown value of its type.
func (prover *prover) assignPattern(pattern *shimast.Node, stored value) {
	prover.givenByPattern(stored, pattern)

	if pattern.Kind == shimast.KindArrayLiteralExpression {
		for position, element := range pattern.Elements() {
			if taken, known := prover.takenValue(element, position, stored); known {
				prover.assign(element, taken)
			} else {
				prover.assignPart(element, stored)
			}
		}

		return
	}

	for _, property := range pattern.Properties() {
		prover.assignPropertyPart(property, stored)
	}
}

// assignPropertyPart does it for the target of one property.
func (prover *prover) assignPropertyPart(property *shimast.Node, stored value) {
	if taken, known := prover.takenValue(property, settings.FirstElement, stored); known {
		written, _ := patternTargetOf(property)
		prover.assign(written.target, taken)

		return
	}

	switch property.Kind {
	case shimast.KindShorthandPropertyAssignment:
		prover.standsIn(property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer)
		prover.assignPart(property.Name(), stored)
	case shimast.KindPropertyAssignment:
		prover.implicitName(property.Name())
		prover.assignPart(property.Initializer(), stored)
	default:
		prover.exposeCopied(property.Expression(), stored)
		prover.assign(skipOuter(property.Expression()), prover.destructured(property.Expression(), stored))
	}
}

// exposeCopied exposes a value that a rest element of an object pattern copies
// when a field of it is an object: the copy holds the same one.
func (prover *prover) exposeCopied(target *shimast.Node, stored value) {
	own := ownShapeOf(stored)
	if own == nil || slices.ContainsFunc(own.fields, func(field *field) bool {
		inner, _ := optionalInner(field.shape)

		return inner.kind != shapeScalar
	}) {
		prover.exposePart(target, stored, map[visitedValue]bool{})
	}
}

// assignPart does it for one target whose value is not known: a pattern itself,
// a rest element or a target with a default value.
func (prover *prover) assignPart(target *shimast.Node, stored value) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindOmittedExpression:
	case shimast.KindSpreadElement:
		prover.assignPart(target.Expression(), stored)
	case shimast.KindBinaryExpression:
		prover.standsIn(target.AsBinaryExpression().Right)
		prover.assignPart(target.AsBinaryExpression().Left, stored)
	default:
		prover.exposePart(target, stored, map[visitedValue]bool{})
		prover.assign(target, prover.destructured(target, stored))
	}
}

// exposePart exposes a value of which a target of a pattern gets a part that is
// not followed: the type of the target can allow a write that breaks a condition
// of it. seen are the values that were followed already: a literal can name one
// twice.
func (prover *prover) exposePart(target *shimast.Node, stored value, seen map[visitedValue]bool) {
	if !prover.analyzer.isReference(target) || !firstVisit(seen, stored) {
		return
	}

	own := ownShapeOf(stored)
	if own == nil {
		for _, part := range partsOfValue(stored) {
			prover.exposePart(target, part, seen)
		}

		return
	}

	declared := prover.analyzer.writtenType(target)
	if declared == nil || prover.analyzer.breaksInside(declared, own) {
		prover.exposeValue(stored)
	}
}

// defaultLeftOut is why a name that a default value assigns is not known after it.
const defaultLeftOut = "assigned in a default value, which can be left out"

// standsIn evaluates the default value of a target, which runs or not: what it asserts holds only
// where it runs.
func (prover *prover) standsIn(standard *shimast.Node) value {
	if standard == nil {
		return unknownValue()
	}

	if bound, found := prover.analyzer.defaultInDeclaration(standard); found {
		return prover.obligateDefault(standard, bound.declared, "variable "+nodeText(prover.file, bound.name))
	}

	path := prover.path
	fallback := prover.value(standard)
	prover.path = path
	prover.havoc(standard, defaultLeftOut)

	return fallback
}

// defaultInDeclaration is what a default value in the pattern of a variable stands in for,
// or false for one that has no declared type.
func (analyzer *Analyzer) defaultInDeclaration(standard *shimast.Node) (patternName, bool) {
	whole := standard.Parent
	for whole.Kind == shimast.KindBindingElement {
		whole = whole.Parent.Parent
	}

	if whole == standard.Parent || whole.Kind != shimast.KindVariableDeclaration || whole.Type() == nil {
		return unnamedPart(), false
	}

	names, _ := analyzer.patternNames(whole.Name(), analyzer.shapeOf(whole.Type()))
	for _, bound := range names {
		if bound.fallback == standard {
			return bound, true
		}
	}

	return unnamedPart(), false
}

func unnamedPart() patternName {
	return patternName{name: nil, declared: nil, fallback: nil, isMissable: false}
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

	name, named := prover.analyzer.propertyName(written.property)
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

// takenPart is the element an array pattern takes, which is undefined for a position behind
// the last one.
func (prover *prover) takenPart(stored value, position int, target *shimast.Node) (value, bool) {
	if stored.array == nil {
		return unknownValue(), false
	}

	return prover.indexRead(stored.array, position, target), true
}

// declaredShapeOf is the declared type of the field a name refers to, a shape
// without checks, or one that cannot be checked when the object that has the
// field is not followed and can have a condition.
func (prover *prover) declaredShapeOf(name *shimast.Node) *shape {
	if declared := prover.fieldType(name); declared != nil {
		return declared
	}

	return prover.openField(name)
}

// openField is the type of a field of an object that the plugin does not follow:
// it cannot be checked when the object can have a condition.
func (prover *prover) openField(name *shimast.Node) *shape {
	if prover.isObjectWithoutContract(name.Parent) && !prover.lacksField(name) {
		return anythingShape()
	}

	unknown := newShape(shapeUnsupported, "the type of "+nodeText(prover.file, name.Parent))
	unknown.unfollowed = true

	return unknown
}

// lacksField reports whether an object type that the plugin has worked out does not have the
// field that TypeScript finds there. Then the type is not the whole one, and shows nothing.
func (prover *prover) lacksField(name *shimast.Node) bool {
	declared := prover.objectType(name.Parent.Expression())
	if declared == nil || declared.kind != shapeObject || declared.open {
		return false
	}

	_, found := declared.field(name.Text())

	return !found
}

// declaresField reports whether a declaration makes a field: a parameter of a
// constructor, a get and a set can be one too, and this.price = 1 in a JavaScript class. A
// variable is a field of its namespace, Shop.price, and of globalThis.
func declaresField(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindPropertySignature ||
		declaration.Kind == shimast.KindPropertyDeclaration || declaration.Kind == shimast.KindParameter ||
		declaration.Kind == shimast.KindGetAccessor || declaration.Kind == shimast.KindSetAccessor ||
		declaration.Kind == shimast.KindBinaryExpression || declaration.Kind == shimast.KindVariableDeclaration
}

// The array methods that add elements to an array.
const (
	pushMethod       = "push"
	unshiftMethod    = "unshift"
	popMethod        = "pop"
	valuesMethod     = "values"
	entriesMethod    = "entries"
	sliceMethod      = "slice"
	reverseMethod    = "reverse"
	copyWithinMethod = "copyWithin"
	keysMethod       = "keys"
	getMethod        = "get"
	// toReversedMethod gives a new array.
	toReversedMethod = "toReversed"
	concatMethod     = "concat"
	flatMethod       = "flat"
	flatMapMethod    = "flatMap"
	withMethod       = "with"
	toSplicedMethod  = "toSpliced"
	fromMethod       = "from"
	shiftMethod      = "shift"
	fillMethod       = "fill"
	spliceMethod     = "splice"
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
// receiver must keep, or nil when the receiver is no array. The declared type
// shows it for one of two arrays that a condition chooses.
func (prover *prover) changedElement(callee *shimast.Node, receiver value) *shape {
	if receiver.array != nil {
		return prover.writtenElement(callee.Expression(), receiver.array, prover.analyzer.filledPositions(callee))
	}

	return prover.analyzer.elementWritten(
		prover.changedType(callee.Expression()), prover.analyzer.filledPositions(callee))
}

// filledPositions are the names of the positions of a tuple that a call such as
// pair.fill(value, 1) writes, or nil when they are not known.
func (analyzer *Analyzer) filledPositions(callee *shimast.Node) nameSet {
	call := outerParent(callee).parent
	length, isTuple := analyzer.lengthOfTuple(callee.Expression())

	method, _ := analyzer.accessedName(callee)
	if method != fillMethod || !isTuple || slices.ContainsFunc(call.Arguments(), isSpread) {
		return nil
	}

	bounds := []int{settings.FirstElement, length}

	written := call.Arguments()[min(singleArgument, len(call.Arguments())):]
	if len(written) > len(bounds) {
		return nil
	}

	for index, bound := range written {
		position, known := analyzer.positionNamed(bound)
		if !known {
			return nil
		}

		bounds[index] = min(position, length)
	}

	positions := nameSet{}
	for position := bounds[settings.FirstElement]; position < bounds[singleArgument]; position++ {
		positions[strconv.Itoa(position)] = true
	}

	return positions
}

// positionNamed is the position of a list that an expression names, or false when it is not one
// number from the first position on.
func (analyzer *Analyzer) positionNamed(expression *shimast.Node) (int, bool) {
	name, known := analyzer.singleNameOfKey(expression)
	if !known {
		return settings.FirstElement, false
	}

	position, parseError := strconv.Atoi(name)

	return position, parseError == nil && position >= settings.FirstElement
}

// obligateArrayChange records that every element push, unshift, splice or
// fill adds to an array with a declared element type satisfies it.
func (prover *prover) obligateArrayChange(node, callee *shimast.Node, receiver value, arguments []value) {
	if !isMemberAccess(callee) {
		return
	}

	prover.keepsLength(node, callee)
	prover.keepsPositions(node, callee)

	added := prover.addedArguments(node, callee)
	if added.first >= added.end {
		return
	}

	prover.exposeUntyped(callee.Expression(), receiver)

	if prover.evolvingList(callee.Expression()) != nil {
		// The list has the type of what is put into it, so everything fits.
		return
	}

	element := prover.changedElement(callee, receiver)
	if element == nil {
		return
	}

	for index := added.first; index < added.end; index++ {
		position := "items[" + strconv.Itoa(index-added.first) + "]"
		where := place{
			node: node.Arguments()[index],
			target: target(
				argumentPrefix+position, ofCallee+nodeText(prover.file, callee), passesPrefix+position, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   receiver.array == nil,
		}

		prover.obligateStrongerPlaces(heldNamePrefix+arrayTypeName, callee.Expression(), []*shape{element}, where)

		if prover.analyzer.hasConditions(element) {
			prover.obligateAdded(element, receiver, arguments[index], where)
		} else {
			prover.obligateAddedSetters(element, arguments[index], where)
			prover.obligatePlainAdded(element, arguments[index], where)
		}
	}
}

// keepsLength leaves a call undecided that can change the number of the elements
// of a tuple: TypeScript allows it, and goes on relying on the number.
func (prover *prover) keepsLength(node, callee *shimast.Node) {
	method, known := prover.analyzer.accessedName(callee)
	if known && !slices.Contains([]string{pushMethod, popMethod, shiftMethod, unshiftMethod, spliceMethod}, method) {
		return
	}

	if _, isTuple := prover.analyzer.lengthOfTuple(callee.Expression()); !isTuple {
		return
	}

	text := nodeText(prover.file, callee.Expression())
	prover.obligateUnknown(anythingShape(), place{
		node: node,
		target: target("number of elements of "+text, " after "+nodeText(prover.file, callee),
			"leaves "+text, equalsText),
		path: "", condition: nil, optional: false, written: false,
	}, "the number of elements of "+text)
}

// keepsPositions leaves a call undecided that can move an element of a tuple to a position
// with another type: TypeScript allows it, and goes on relying on the types.
func (prover *prover) keepsPositions(node, callee *shimast.Node) {
	method, _ := prover.analyzer.accessedName(callee)
	if !slices.Contains([]string{reverseMethod, sortMethod, copyWithinMethod}, method) {
		return
	}

	tuple := prover.changedType(callee.Expression())
	if tuple == nil || !slices.ContainsFunc(distributed(tuple), prover.analyzer.asksByPosition) {
		return
	}

	text := nodeText(prover.file, callee.Expression())
	prover.obligateUnknown(anythingShape(), place{
		node: node,
		target: target("positions of the elements of "+text, " after "+nodeText(prover.file, callee),
			"moves the elements of "+text, equalsText),
		path: "", condition: nil, optional: false, written: false,
	}, "the positions of the elements of "+text)
}

// asksByPosition reports whether a type is a tuple with a condition that is not the one of
// every position.
func (analyzer *Analyzer) asksByPosition(container *shape) bool {
	return container.kind == shapeTuple && analyzer.hasConditions(container) &&
		len(analyzer.withoutAlike(container.members)) > singleMember
}

// exposeAddedArguments exposes, after a call of push, unshift, splice or fill, what it
// added to an array whose element type has no conditions, or is not known: the array gives
// it out under a type that allows every write.
func (prover *prover) exposeAddedArguments(node, callee *shimast.Node, receiver value, arguments []value) {
	if !isMemberAccess(callee) {
		return
	}

	element := prover.changedElement(callee, receiver)
	if element == nil && receiver.array != nil {
		element = anythingShape()
	}

	if element == nil || prover.analyzer.hasConditions(element) {
		return
	}

	added := prover.addedArguments(node, callee)
	for index := added.first; index < added.end; index++ {
		prover.exposeAdded(element, node.Arguments()[index], arguments[index])
	}
}

// exposeAdded exposes an argument, or every element of a spread one, that a method
// adds to an array of elements of the type.
func (prover *prover) exposeAdded(element *shape, node *shimast.Node, argument value) {
	if isSpread(node) {
		prover.exposeElementsTo(element, prover.spreadOr(node, argument))
	} else {
		prover.exposeTo(element, argument)
	}
}

// withoutAdded are the arguments of a call without the values that it only puts into an
// array the prover knows: the element type of that array, and not the parameter of the
// library, says how they can change there.
func (prover *prover) withoutAdded(
	node, callee *shimast.Node, receiver value, arguments []value, lent lending,
) []value {
	if lent.replaced || !isMemberAccess(callee) || receiver.array == nil ||
		prover.changedElement(callee, receiver) == nil {
		return arguments
	}

	arguments = slices.Clone(arguments)

	added := prover.addedArguments(node, callee)
	for index := added.first; index < added.end; index++ {
		arguments[index] = unknownValue()
	}

	return arguments
}

// obligateAdded records that an argument, or every element of a spread one,
// satisfies the element type of the array it is added to.
func (prover *prover) obligateAdded(element *shape, receiver, argument value, where place) {
	isSpreadList := where.node.Kind == shimast.KindSpreadElement
	if isSpreadList {
		prover.exposeAdded(element, where.node, argument)
	}

	if isSpreadList {
		if prover.keepsWritten(element, where.node, argument) {
			prover.obligateAddedSetters(element, argument, where)
		} else {
			prover.obligateUnknown(element, where, "the elements of "+nodeText(prover.file, where.node))
		}

		return
	}

	where.written = receiver.array == nil
	prover.heldByWeaker(element, argument, identityOf(receiver))
	prover.obligateShape(element, argument, where)
}

// keepsWritten reports whether the type of an argument that the prover does not
// know, or of the elements of a spread one, asks for all that another type does.
// A function captures names whose values the prover does not know, but their
// types still hold.
func (prover *prover) keepsWritten(declared *shape, expression *shimast.Node, argument value) bool {
	// The type says nothing about a value that nothing checks, or that may not be there.
	if argument.isUnchecked() || argument.mayBeAbsent() && !acceptsUndefined(declared) {
		return false
	}

	var written *shape

	switch {
	case expression.Kind == shimast.KindSpreadElement:
		written = prover.analyzer.checkedElements(expression.Expression())
	case !argument.isKnown():
		written = prover.analyzer.checkedType(expression)
	case argument.isScalar():
		written = prover.analyzer.partWithDefault(expression)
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

	switch {
	case written.kind == shapeUnion:
		return all(written.members, func(member *shape) bool { return analyzer.fulfils(member, declared, seen) })
	case written.kind == shapeLiteral && written.literal == undefinedText:
		return acceptsUndefined(declared)
	default:
		asked, _ := optionalInner(declared)

		return written.kind == asked.kind && analyzer.fulfilsKind(written, asked, seen)
	}
}

// fulfilsKind is fulfils for two types of one kind.
func (analyzer *Analyzer) fulfilsKind(written, declared *shape, seen map[shapePair]bool) bool {
	switch declared.kind {
	case shapeObject:
		return analyzer.fulfilsFields(written, declared, seen)
	case shapeArray:
		return analyzer.fulfils(written.element(), declared.element(), seen)
	case shapeScalar:
		return sameContract(written, declared)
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
