package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The bounds of the length of a JavaScript array: an integer from 0 to
// 2^32 - 1.
const (
	shortestLength = 0
	longestLength  = 4294967295
)

// notFound is the position that a search in a text or a list returns when
// nothing matches.
const notFound = -1

// freshValue is a new value that satisfies a declared shape: a parameter, a
// field of a checked object, an element of a checked array, or the result of
// a call with a declared return type. It returns the value and the facts the
// value satisfies; the caller decides under which condition they hold. node,
// when not nil, has the type of the value. A value of a union with undefined
// is undefined or satisfies the other member.
func (prover *prover) freshValue(declared *shape, label string, node *shimast.Node) (value, []smt.Term) {
	if inner, union := optionalInner(declared); union {
		fresh, facts := prover.freshValue(inner, label, node)
		absent := prover.freshVariable(smt.Boolean)

		guarded := make([]smt.Term, settings.EmptyLength, len(facts))
		for _, fact := range facts {
			guarded = append(guarded, smt.Or(absent, fact))
		}

		return fresh.withAbsent(absent), guarded
	}

	return prover.freshPresent(declared, label, node)
}

// freshPresent is freshValue for a type that is no union with undefined.
func (prover *prover) freshPresent(declared *shape, label string, node *shimast.Node) (value, []smt.Term) {
	if declared.kind == shapeAnything && declared.indexed != nil {
		return objectOf(shapedObject(declared, label)), nil
	}

	switch declared.kind {
	case shapeScalar:
		term := prover.freshVariable(sortOfPrimitive(declared.contract.Primitive))
		if declared.contract.Predicate == nil {
			return scalarValue(term), nil
		}

		return scalarValue(term), []smt.Term{smt.ApplyPredicate(declared.contract.Predicate, term)}
	case shapeObject:
		return objectOf(shapedObject(declared, label)), nil
	case shapeArray:
		return arrayOf(prover.shapedArray(declared, label)), nil
	default:
		return prover.opaqueOf(node, label+" (a "+declared.name+" value the prover does not analyse)"), nil
	}
}

// assumeFresh is freshValue whose facts always hold.
func (prover *prover) assumeFresh(declared *shape, label string, node *shimast.Node) value {
	fresh, facts := prover.freshValue(declared, label, node)
	prover.assume(facts, label+": "+shapeLabel(declared))

	return fresh
}

// observeValue adds a number, string or boolean to the values a
// counterexample shows.
func (prover *prover) observeValue(label string, observed value) {
	if observed.isScalar() {
		prover.observe = append(prover.observe, smt.Observed{Label: label, Term: observed.term})
	}

	if observed.mayBeAbsent() {
		prover.observe = append(prover.observe, smt.Observed{Label: absentLabel + label, Term: *observed.absent})
	}
}

// assume adds facts as hypotheses, described by text.
func (prover *prover) assume(facts []smt.Term, text string) {
	if len(facts) == settings.EmptyLength {
		return
	}

	prover.hypotheses = append(prover.hypotheses, facts...)
	prover.hypothesisText = append(prover.hypothesisText, text)
}

// optionalInner returns the other member of a union with undefined, and
// whether the shape is such a union.
func optionalInner(declared *shape) (*shape, bool) {
	const optionalMembers = 2

	if declared.kind != shapeUnion || len(declared.members) != optionalMembers {
		return declared, false
	}

	for index, member := range declared.members {
		if member.kind == shapeLiteral && member.literal == undefinedText {
			return declared.members[optionalMembers-singleMember-index], true
		}
	}

	return declared, false
}

// optionalShape is the union of a shape with undefined.
func optionalShape(inner *shape) *shape {
	return newShape(shapeUnion, inner.name+" | "+undefinedText, inner, literalShape(undefinedText))
}

func (current *shape) field(name string) (*field, bool) {
	found := fieldNamed(current.fields, name)

	return found, found != nil
}

// fieldNamed is the field with a name, or nil.
func fieldNamed(fields []*field, name string) *field {
	for _, candidate := range fields {
		if candidate.name == name {
			return candidate
		}
	}

	return nil
}

// readField reads a field of an object. A field of a checked object carries
// the condition of its declared type; a readonly field read again is the same
// value, and a mutable field is the same value until a call or a write.
func (prover *prover) readField(object *objectValue, name string, node *shimast.Node) value {
	if object.undecided != "" {
		return prover.undecided(prover.orderedField(object, name, node), object.label+"."+name, object.undecided)
	}

	return prover.orderedField(object, name, node)
}

// orderedField reads a field of an object that is not an element of a
// sorted array.
func (prover *prover) orderedField(object *objectValue, name string, node *shimast.Node) value {
	if object.merged != nil {
		reading := mergedReading{prover: prover, node: node, name: name, read: map[*objectValue]value{}}

		return reading.fieldOfChoice(object)
	}

	if followed, found := prover.followedField(object, name, node); found {
		return followed
	}

	return prover.typedField(object, name, node)
}

// typedField reads a field of an object in an epoch in which everything can have changed: what
// the type of the object says, or the literal that was made in this epoch.
func (prover *prover) typedField(object *objectValue, name string, node *shimast.Node) value {
	label := object.label + "." + name
	if object.identity.stale(prover.epoch) {
		return prover.staleField(object, name, node, label)
	}

	if contract := object.identity.contractAt(prover.epoch); contract != nil {
		label += " after " + object.identity.contracts[prover.epoch].call

		return prover.shapedField(object, contract, name, node, label)
	}

	if object.isLiteral && (!object.mutable || prover.epoch <= object.epoch) {
		return partOfLiteral(object, name, literalField(object, name))
	}

	if object.shape == nil {
		return prover.opaqueOf(node, label+" (a field of an object the prover does not analyse)")
	}

	return prover.shapedField(object, object.shape, name, node, label)
}

// mergedReading reads one field of the objects that conditions choose from. Two
// conditions can choose the same object, so each one is read once: the ways to
// it double with every condition.
type mergedReading struct {
	prover *prover
	node   *shimast.Node
	read   map[*objectValue]value
	name   string
}

func (reading *mergedReading) fieldOf(object *objectValue) value {
	if known, found := reading.read[object]; found {
		return known
	}

	var current value

	if object.merged == nil || object.undecided != "" {
		current = reading.prover.readField(object, reading.name, reading.node)
	} else {
		current = reading.fieldOfChoice(object)
	}

	reading.read[object] = current

	return current
}

// fieldOfChoice reads the field of the two objects a condition chooses from.
func (reading *mergedReading) fieldOfChoice(object *objectValue) value {
	return mergeValue(object.merged.condition,
		reading.fieldOf(object.merged.whenTrue), reading.fieldOf(object.merged.whenFalse))
}

// staleField is a field of an object that may have been changed through a
// reference without its contract: an unknown number, string or boolean, or
// an unknown object that is just as stale. A field that can be absent is undefined, too.
func (prover *prover) staleField(object *objectValue, name string, node *shimast.Node, label string) value {
	unknown := prover.unknownField(object, name, node, label)
	if !prover.canBeMissing(object, name, node) {
		return unknown
	}

	// Whether the field is there is not known either.
	return unknown.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix+exposedReason).term)
}

// unknownField is a value that nobody knows of the type of a field.
func (prover *prover) unknownField(object *objectValue, name string, node *shimast.Node, label string) value {
	common := staleFieldSort(prover.analyzer, object, name, node)
	if common.isScalar {
		return prover.opaqueValue(common.sort, label+exposedReason)
	}

	inner := unknownObject(label)
	inner.identity.exposedSince = object.identity.exposedSince

	// Nothing is known about which object it is: any that the container can hold.
	result := objectOf(inner)
	result.source = node

	return result
}

// canBeMissing reports whether a field can be undefined by its declaration: TypeScript shows
// what the last test or assignment in this code says, and another name for the object can
// have changed it since.
func (prover *prover) canBeMissing(object *objectValue, name string, node *shimast.Node) bool {
	if object.shape != nil {
		if declared, found := object.shape.field(name); found {
			return declared.optional || acceptsUndefined(declared.shape)
		}
	}

	if node == nil {
		return false
	}

	types := typeParts(prover.analyzer.checker.GetTypeAtLocation(node))
	if symbol := prover.symbolOf(node); symbol != nil {
		types = append(types, typeParts(prover.analyzer.checker.GetTypeOfSymbol(symbol))...)
	}

	return slices.ContainsFunc(types, func(part *shimchecker.Type) bool {
		return part.Flags()&shimchecker.TypeFlagsUndefined != noFlags
	})
}

// staleFieldSort is the sort of a field that is a number, string or boolean, whether the field
// can be undefined, and false for one that is something else: the type of the node read, or
// without a node (an obligation reads it) the declared type of the field.
func staleFieldSort(analyzer *Analyzer, object *objectValue, name string, node *shimast.Node) partSort {
	if node != nil {
		return analyzer.sortOfParts(analyzer.checker.GetTypeAtLocation(node))
	}

	common := partSort{sort: smt.Float, acceptsUndefined: false, isScalar: false}
	if object.shape == nil {
		return common
	}

	declared, found := object.shape.field(name)
	if !found {
		return common
	}

	inner, union := optionalInner(declared.shape)

	common.acceptsUndefined = union || declared.optional
	if inner.kind == shapeScalar {
		common.sort, common.isScalar = sortOfPrimitive(inner.contract.Primitive), true
	}

	return common
}

// shapedField reads a field of a checked object, of the declared type
// objectShape.
func (prover *prover) shapedField(
	object *objectValue,
	objectShape *shape,
	name string,
	node *shimast.Node,
	label string,
) value {
	declared, found := objectShape.field(name)
	if !found {
		return prover.opaqueOf(node, label+" (not a field of "+objectShape.name+")")
	}

	if cached, found := prover.cachedField(object, name); found {
		return cached
	}

	fieldShape := declared.shape
	if declared.optional {
		fieldShape = optionalShape(fieldShape)
	}

	fieldValue := prover.assumeFresh(fieldShape, label, node)
	if object.identity.returned {
		prover.onlyDeclared(fieldValue, label)
	}

	adopt(fieldValue, object, nil)
	prover.observeValue(label, fieldValue)

	if declared.readonly {
		object.rememberReadonly(name, fieldValue, prover.epoch)
	} else {
		object.remember(name, fieldValue, prover.epoch)
	}

	return fieldValue
}

// keepsReadonly reports whether a readonly part read in an epoch is still
// the same after any code: the function made the object, no other reference can write
// it, and the code that runs through a generator has not run since.
func (prover *prover) keepsReadonly(container *identity, epoch int) bool {
	return container.made && min(epoch, prover.epoch) >= prover.resumed && !container.isLoose()
}

// partOfLiteral is the value of a field that is read out of an object literal
// with a declared type: another name for a part of it, which has the type of
// the field from now on. A write through a weaker type reaches the literal, too.
func partOfLiteral(object *objectValue, name string, read value) value {
	if object.shape == nil {
		return read
	}

	declared, found := object.shape.field(name)
	if !found {
		return read
	}

	adopt(read, object, nil)

	return withDeclaredType(declared.shape, read)
}

// withDeclaredType gives an object or array literal without a type the one of the
// field that holds it.
func withDeclaredType(declared *shape, read value) value {
	inner, _ := optionalInner(declared)

	switch {
	case read.object != nil && read.object.isLiteral && read.object.shape == nil && inner.kind == shapeObject:
		typed := *read.object
		typed.shape = inner
		read.object = &typed
	case read.array != nil && read.array.element == nil && inner.kind == shapeArray:
		typed := *read.array
		typed.element = inner.element()
		read.array = &typed
	default:
	}

	return read
}

// partsOfLiteral are the fields of an object literal as partOfLiteral reads them.
func partsOfLiteral(object *objectValue) []objectField {
	fields := slices.Clone(object.literal)
	for index := range fields {
		fields[index].value = partOfLiteral(object, fields[index].name, fields[index].value)
	}

	return fields
}

// literalField reads a field of an object literal: the value written in it,
// or undefined for a field it does not have, unless it can hide it or gets it from its prototype.
func literalField(object *objectValue, name string) value {
	index := slices.IndexFunc(object.literal, func(candidate objectField) bool { return candidate.name == name })
	if index == notFound {
		if object.hides || isInherited(name) {
			return unknownValue()
		}

		return absentValue()
	}

	return object.literal[index].value
}

// isInherited reports whether every object literal gets a member with this name from its prototype
// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-properties-of-the-object-prototype-object).
func isInherited(name string) bool {
	return slices.Contains(objectMethods(), name) || slices.Contains([]string{
		constructorMember, prototypeName, getterDefiner, setterOfLegacy, getterFinder, setterFinder,
	}, name)
}

// objectLiteral evaluates { name: value, shorthand, ...spread }. A computed
// name, or a spread of an object whose fields are not known, makes the fields
// unknown.
func (prover *prover) objectLiteral(node *shimast.Node) value {
	written := writtenFields{fields: nil, known: true, hides: false}

	for _, property := range node.Properties() {
		written.add(prover.objectLiteralProperty(property))
	}

	label := nodeText(prover.file, node)

	made := unknownObject(label)
	if written.known {
		made = literalObject(written.fields, label, prover.epoch)
		made.hides = written.hides
	}

	made.identity.isLocal = prover.isLocallyMade(node)

	result := objectOf(made)
	if (made.hides || !written.known) && prover.analyzer.holdsReferences(node) {
		// It can hold what its fields do not show: { ...records }.
		result.source = node
	}

	return result
}

// writtenFields are the fields that the properties of an object literal write.
type writtenFields struct {
	fields []objectField
	// known is unset when a field is written whose name is not known.
	known bool
	// hides is set when a spread object can have more fields than its type shows:
	// types are not exact in TypeScript.
	hides bool
}

// add writes the fields of the next property. One that hides fields can write
// each field before it, too.
func (written *writtenFields) add(next writtenFields) {
	if next.hides {
		for index := range written.fields {
			written.fields[index].value = unknownValue()
		}
	}

	for index := range next.fields {
		written.fields = setField(written.fields, &next.fields[index])
	}

	written.known, written.hides = written.known && next.known, written.hides || next.hides
}

// writes is one field, or an unknown one when its name is not known.
func writes(name string, written value, known bool) writtenFields {
	return writtenFields{fields: []objectField{{name: name, value: written}}, known: known, hides: false}
}

// objectLiteralProperty evaluates one property of an object literal and
// returns the fields it writes.
func (prover *prover) objectLiteralProperty(property *shimast.Node) writtenFields {
	prover.implicitName(property.Name())

	switch property.Kind {
	case shimast.KindSpreadAssignment:
		spread := prover.value(property.Expression())
		prover.implicitRun(property)

		return prover.spreadFields(spread)
	case shimast.KindPropertyAssignment:
		written := prover.stored(prover.value(property.Initializer()))
		name, named := prover.analyzer.fieldName(property)

		return writes(name, written, named)
	case shimast.KindShorthandPropertyAssignment:
		written := prover.stored(prover.readShorthand(property))

		return writes(property.Name().Text(), written, true)
	default:
		name, named := prover.analyzer.fieldName(property)

		return writes(name, unknownValue(), named)
	}
}

// stored is a value as it is stored in an object or array literal: an array
// or object literal stored there can be changed through the outer value.
func (prover *prover) stored(current value) value {
	if current.array != nil && !current.array.mutable {
		mutable := *current.array
		mutable.mutable, mutable.fresh, mutable.epoch, mutable.isInner = true, false, prover.epoch, true
		current.array = &mutable
	}

	if current.object != nil && current.object.isLiteral && !current.object.mutable {
		mutable := *current.object
		mutable.mutable, mutable.epoch, mutable.isInner = true, prover.epoch, true
		current.object = &mutable
	}

	return current
}

// setField adds a field, replacing an earlier field of the same name.
func setField(fields []objectField, next *objectField) []objectField {
	index := slices.IndexFunc(fields, func(candidate objectField) bool { return candidate.name == next.name })
	if index == notFound {
		return append(fields, *next)
	}

	fields[index] = *next

	return fields
}

// spreadFields returns the fields a spread copies: the fields of an object
// literal, or the declared fields of a checked object. The fields of anything
// else are not known.
func (prover *prover) spreadFields(spread value) writtenFields {
	object := spread.object
	if !hasKnownFields(object) || spread.mayBeAbsent() {
		return writtenFields{fields: nil, known: false, hides: false}
	}

	if object.isLiteral && (!object.mutable || prover.epoch <= object.epoch) {
		return writtenFields{fields: partsOfLiteral(object), known: true, hides: object.hides}
	}

	if object.isLiteral {
		return prover.changedParts(object)
	}

	fields := make([]objectField, settings.EmptyLength, len(object.shape.fields))
	for _, declared := range object.shape.fields {
		fields = append(fields, objectField{name: declared.name, value: prover.readField(object, declared.name, nil)})
	}

	return writtenFields{fields: fields, known: true, hides: true}
}

// hasKnownFields reports whether an object is one literal, or one of a checked type.
func hasKnownFields(object *objectValue) bool {
	return object != nil && object.merged == nil && (object.isLiteral || object.shape != nil)
}

// changedParts are the fields that a spread copies from a literal that can have changed since
// it was made: each one as it is now, and maybe others that were written since.
func (prover *prover) changedParts(object *objectValue) writtenFields {
	fields := make([]objectField, settings.EmptyLength, len(object.literal))
	for _, written := range object.literal {
		fields = append(fields, objectField{name: written.name, value: prover.readField(object, written.name, nil)})
	}

	return writtenFields{fields: fields, known: true, hides: true}
}

// bindPattern binds the names of a destructuring pattern. A name taken from
// a field of a known object, or from a part of split, without a default value
// gets that value; every other name is an unanalysed value.
func (prover *prover) bindPattern(pattern *shimast.Node, initial value) {
	prover.givenByPattern(initial, pattern)

	if pattern.Kind == shimast.KindObjectBindingPattern && initial.object != nil && !initial.mayBeAbsent() {
		for _, element := range pattern.Elements() {
			prover.bindObjectElement(element, initial.object)
		}

		return
	}

	if pattern.Kind == shimast.KindArrayBindingPattern {
		for position, element := range pattern.Elements() {
			prover.bindArrayElement(element, position, initial)
		}

		return
	}

	prover.bindUnknownPattern(pattern)
}

// bindArrayElement binds one element of an array destructuring pattern.
func (prover *prover) bindArrayElement(element *shimast.Node, position int, initial value) {
	name := element.Name()
	if name == nil || name.Kind != shimast.KindIdentifier {
		prover.bindUnknownPattern(element)

		return
	}

	symbol := prover.symbolOf(name)
	if symbol == nil {
		return
	}

	if element.AsBindingElement().DotDotDotToken == nil && element.Initializer() == nil {
		if taken, known := prover.takenPart(initial, position, name); known {
			prover.state.set(symbol, taken)

			return
		}
	}

	prover.standsIn(element.Initializer())
	prover.state.set(symbol, prover.destructured(name, initial))
}

// bindObjectElement binds one element of an object destructuring pattern.
func (prover *prover) bindObjectElement(element *shimast.Node, object *objectValue) {
	field, named := prover.analyzer.takenField(element)
	if !named {
		prover.bindUnknownPattern(element)

		return
	}

	if symbol := prover.symbolOf(element.Name()); symbol != nil {
		prover.state.set(symbol, prover.readField(object, field, element.Name()))
	}
}

// takenField is the field that an element of an object pattern gives a name to, and false for a
// rest, a default value, a pattern in the pattern or a computed key that is not known.
func (analyzer *Analyzer) takenField(element *shimast.Node) (string, bool) {
	binding := element.AsBindingElement()

	name := element.Name()
	if binding.DotDotDotToken != nil || binding.Initializer != nil || name == nil ||
		name.Kind != shimast.KindIdentifier {
		return "", false
	}

	if binding.PropertyName != nil {
		return analyzer.propertyName(binding.PropertyName)
	}

	return analyzer.propertyName(name)
}

// literalPropertyName returns a property name written as an identifier, a
// string literal or a numeric literal.
func literalPropertyName(name *shimast.Node) (string, bool) {
	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNumericLiteral:
		return nameText(name), true
	case shimast.KindComputedPropertyName:
		text := name.Expression()
		if text.Kind == shimast.KindStringLiteral || text.Kind == shimast.KindNumericLiteral ||
			text.Kind == shimast.KindNoSubstitutionTemplateLiteral {
			return nameText(text), true
		}

		return "", false
	default:
		return "", false
	}
}

// bindUnknownPattern binds every name of a destructuring pattern to an
// unanalysed value, read once.
func (prover *prover) bindUnknownPattern(pattern *shimast.Node) {
	if pattern.Kind == shimast.KindBindingElement {
		prover.bindUnknownElement(pattern)

		return
	}

	pattern.ForEachChild(func(child *shimast.Node) bool {
		prover.bindUnknownPattern(child)

		return false
	})
}

// bindUnknownElement evaluates the computed key and the default value of an
// element and binds its names.
func (prover *prover) bindUnknownElement(element *shimast.Node) {
	binding := element.AsBindingElement()
	prover.implicitName(binding.PropertyName)

	prover.standsIn(binding.Initializer)
	prover.obligateTakenName(element)

	switch name := element.Name(); {
	case name == nil:
	case name.Kind == shimast.KindIdentifier:
		prover.bindDestructured(name)
	default:
		prover.bindUnknownPattern(name)
	}
}

// bindDestructured binds a name of a destructuring pattern.
func (prover *prover) bindDestructured(name *shimast.Node) {
	if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, prover.opaqueOf(name, name.Text()+" (destructured)"))
	}
}
