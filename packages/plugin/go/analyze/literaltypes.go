package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript infers the type of an object or array literal without the conditions of
// what is put into it: [item] is an Item[], and { item } has an Item, also where no
// annotation says so. A part without an object in it has no condition.

// freeShape is a type that has no condition, whatever its structure is.
func freeShape() *shape {
	free := unresolvedShape()
	free.contractFree = true

	return free
}

// partType is the type of a value that is put into a literal or passed to a call, or
// nil when it can have a condition that nothing written says.
func (prover *prover) partType(expression *shimast.Node) *shape {
	if found := prover.analyzer.checker.GetTypeAtLocation(expression); !mayBeObject(found) {
		return prover.analyzer.primitiveType(found)
	}

	if declared := prover.objectType(expression); declared != nil {
		return prover.withMissing(declared, expression)
	}

	if prover.variables.waits || prover.mayPassConditions(expression) {
		return nil
	}

	return freeShape()
}

// withMissing adds undefined and null to a type where TypeScript has them and no annotation
// says so: items.pop() and an optional parameter can be undefined.
func (prover *prover) withMissing(declared *shape, expression *shimast.Node) *shape {
	if declared.unresolved || declared.kind == shapeAnything {
		return declared
	}

	members := flattened(declared)
	missing := slices.DeleteFunc(
		slices.Clone(typeParts(prover.analyzer.checker.GetTypeAtLocation(expression))),
		func(one *shimchecker.Type) bool {
			return one.Flags()&shimchecker.TypeFlagsNullable == noFlags ||
				slices.ContainsFunc(members, isAmong([]*shape{prover.analyzer.primitiveType(one)}))
		},
	)

	if len(missing) == settings.EmptyLength {
		return declared
	}

	for _, one := range missing {
		members = append(members, prover.analyzer.primitiveType(one))
	}

	return prover.analyzer.unionOf(members)
}

// primitiveType is what TypeScript infers for a value that is no object: a number and a
// string lose their condition.
func (analyzer *Analyzer) primitiveType(current *shimchecker.Type) *shape {
	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		members := make([]*shape, settings.EmptyLength, len(current.Types()))
		for _, member := range current.Types() {
			members = append(members, analyzer.primitiveType(member))
		}

		return analyzer.unionOf(members)
	}

	if keyword, isScalar := scalarKeyword(current.Flags()); isScalar {
		return analyzer.keywordShape(keyword)
	}

	return otherPrimitiveType(current.Flags())
}

// scalarKeyword is the keyword of a number, a string or a boolean, or false.
func scalarKeyword(flags shimchecker.TypeFlags) (shimast.Kind, bool) {
	switch {
	case flags&shimchecker.TypeFlagsNumberLike != noFlags:
		return shimast.KindNumberKeyword, true
	case flags&shimchecker.TypeFlagsStringLike != noFlags:
		return shimast.KindStringKeyword, true
	case flags&shimchecker.TypeFlagsBooleanLike != noFlags:
		return shimast.KindBooleanKeyword, true
	default:
		return shimast.KindUnknown, false
	}
}

// otherPrimitiveType is a primitive type that has no conditions in the library.
func otherPrimitiveType(flags shimchecker.TypeFlags) *shape {
	switch {
	case flags&shimchecker.TypeFlagsBigIntLike != noFlags:
		return typeofShape(bigIntegerName)
	case flags&shimchecker.TypeFlagsESSymbolLike != noFlags:
		return typeofShape(symbolName)
	case flags&shimchecker.TypeFlagsNull != noFlags:
		return literalShape("null")
	case flags&(shimchecker.TypeFlagsUndefined|shimchecker.TypeFlagsVoid) != noFlags:
		return literalShape(undefinedText)
	default:
		return freeShape()
	}
}

func (analyzer *Analyzer) keywordShape(keyword shimast.Kind) *shape {
	contract, _ := primitiveCondition(keyword)

	return analyzer.scalarShape(contract)
}

// listType is the type of an array literal, or nil when one of its elements is not
// known. What an empty one gets later is not known either. Where TypeScript infers a
// tuple, such as under a pattern or in Promise.all, each place has its own type.
func (prover *prover) listType(literal *shimast.Node) *shape {
	if len(literal.Elements()) == settings.EmptyLength {
		return nil
	}

	if shimchecker.IsTupleType(prover.analyzer.checker.GetTypeAtLocation(literal)) &&
		!slices.ContainsFunc(literal.Elements(), isSpread) {
		return prover.tupleType(literal)
	}

	elements := make([]*shape, settings.EmptyLength, len(literal.Elements()))

	for _, element := range prover.analyzer.withoutNewEmpty(literal.Elements()) {
		found := prover.typeOfElement(element)
		if found == nil {
			return nil
		}

		elements = append(elements, found)
	}

	return prover.analyzer.newList(prover.analyzer.unionOf(prover.analyzer.differentElements(elements)))
}

// differentElements are the types of the elements of a list, each once. Objects without a
// condition are one type, unless there is one with a condition beside them: TypeScript lets
// a field be written then that each of them has.
func (analyzer *Analyzer) differentElements(elements []*shape) []*shape {
	isFree := func(element *shape) bool {
		return !isPrimitiveShape(element) && analyzer.isContractFree(element, map[*shape]bool{})
	}

	var different []*shape

	found := map[string]bool{}

	for _, element := range elements {
		if identity := analyzer.identityOf(element); !found[identity] {
			found[identity] = true

			different = append(different, element)
		}
	}

	if !slices.ContainsFunc(different, isFree) || slices.ContainsFunc(different, func(element *shape) bool {
		return !isPrimitiveShape(element) && !isFree(element)
	}) {
		return different
	}

	return append(slices.DeleteFunc(different, isFree), freeShape())
}

// tupleType is listType for a tuple. A new empty list keeps its position, and is a list of
// nothing.
func (prover *prover) tupleType(literal *shimast.Node) *shape {
	elements := make([]*shape, settings.EmptyLength, len(literal.Elements()))

	for _, element := range literal.Elements() {
		found := freeShape()
		if isEmptyLiteral(element) {
			found = arrayShape(prover.analyzer.unionOf(nil))
		} else if !prover.analyzer.isNewEmpty(element) {
			found = prover.typeOfElement(element)
		}

		if found == nil {
			return nil
		}

		elements = append(elements, found)
	}

	return newShape(shapeTuple, nodeText(sourceFileOf(literal), literal), elements...)
}

// typeOfElement is the type of what stands at one place of an array literal.
func (prover *prover) typeOfElement(element *shimast.Node) *shape {
	found := prover.partType(spreadOr(element))
	if isSpread(element) {
		return prover.elementTypeOf(found)
	}

	return found
}

// literalType is the type of an object literal, or nil when one of its fields is not
// known.
func (prover *prover) literalType(literal *shimast.Node) *shape {
	made := newShape(shapeObject, nodeText(sourceFileOf(literal), literal))
	made.inferred = true

	for _, property := range literal.Properties() {
		added := prover.fieldsOfProperty(property)
		if added == nil {
			return nil
		}

		for index, next := range added {
			added[index] = prover.writtenOver(fieldNamed(made.fields, next.name), next)
		}

		made.fields = replaceFields(made.fields, added)
	}

	return made
}

// fieldsOfProperty are the fields that one property of an object literal writes, or nil
// when they are not known.
func (prover *prover) fieldsOfProperty(property *shimast.Node) []*field {
	if isSpreadProperty(property) {
		return prover.fieldsOfSpread(property.Expression())
	}

	name, known := prover.analyzer.propertyName(property.Name())
	value := prover.typeOfProperty(property)

	if !known || value == nil {
		return nil
	}

	return []*field{{
		shape: value, name: name, optional: false, readonly: false, private: false,
		numeric: property.Name().Kind == shimast.KindNumericLiteral,
		method:  property.Kind == shimast.KindMethodDeclaration, computed: false, inferred: false,
	}}
}

// fieldsOfSpread are copies of the fields of what is spread, or nil when the object can
// have others.
func (prover *prover) fieldsOfSpread(copied *shimast.Node) []*field {
	spread := prover.objectType(copied)
	if spread == nil {
		return nil
	}

	// Nothing is copied of undefined, null or false.
	parts := distributed(spread)
	objects := slices.DeleteFunc(slices.Clone(parts), isPrimitiveShape)

	if len(objects) != singleMember {
		return nil
	}

	fields, known := prover.analyzer.objectFields(objects[settings.FirstElement])
	if !known {
		return nil
	}

	copies := make([]*field, settings.EmptyLength, len(fields))

	for _, original := range fields {
		next := *original
		next.readonly = false
		next.optional = original.optional || len(parts) > singleMember
		copies = append(copies, &next)
	}

	return copies
}

// typeOfProperty is the type of what a property writes. A get and a set are told apart
// where the field is accessed.
func (prover *prover) typeOfProperty(property *shimast.Node) *shape {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		return prover.partType(property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return prover.typeOfShorthand(property.Name())
	case shimast.KindJsxAttribute:
		if given := attributeExpression(property); given != nil {
			return prover.partType(given)
		}

		return literalShape("true")
	case shimast.KindMethodDeclaration:
		return prover.analyzer.signatureShape(property, property)
	default:
		return nil
	}
}

// typeOfShorthand is the type of the variable in { name }.
func (prover *prover) typeOfShorthand(name *shimast.Node) *shape {
	if found := prover.analyzer.checker.GetTypeAtLocation(name); !mayBeObject(found) {
		return prover.analyzer.primitiveType(found)
	}

	symbol := prover.assignedSymbol(name)
	if declared := prover.variableType(symbol); declared != nil || prover.mayHoldConditions(symbol) {
		return declared
	}

	return freeShape()
}

// writtenOver is a field of an object literal that has been written before. One that a
// spread can lack leaves what was there, so a new value has to fit both.
func (prover *prover) writtenOver(earlier, next *field) *field {
	if earlier == nil || !next.optional {
		return next
	}

	either := *next
	either.shape = prover.analyzer.askedByAll([]*shape{earlier.shape, next.shape})
	either.optional = earlier.optional

	return &either
}

// collectionType is the type of a new Set or Map of the standard library that is made from
// a list, or nil.
func (prover *prover) collectionType(call *shimast.Node) *shape {
	use := prover.analyzer.instantiationOf(call)

	class := skipOuter(use.Expression())
	if class.Kind != shimast.KindIdentifier || !prover.analyzer.callsStandardLibrary(call) {
		return nil
	}

	if len(use.TypeArguments()) > settings.EmptyLength {
		return prover.writtenCollection(use, class.Text())
	}

	if len(call.Arguments()) != singleArgument {
		return nil
	}

	return prover.collectionOf(class.Text(), call.Arguments()[settings.FirstElement])
}

// collectionOf is the type of a new Set or Map that is made from a list, or nil.
func (prover *prover) collectionOf(name string, list *shimast.Node) *shape {
	switch name {
	case setTypeName:
		if element := prover.elementTypeOf(prover.partType(list)); element != nil {
			return newShape(shapeSet, setTypeName, prover.analyzer.withoutPrimitiveConditions(element))
		}
	case mapTypeName:
		if entry := prover.entryType(skipOuter(list)); entry != nil {
			return newShape(shapeMap, mapTypeName,
				prover.analyzer.withoutPrimitiveConditions(entry.members[keyMember]),
				prover.analyzer.withoutPrimitiveConditions(entry.members[valueMember]))
		}
	default:
	}

	return nil
}

// writtenCollection is the type of new Map<string, Item>(), or nil for a class of the standard
// library that is no collection the plugin checks.
func (prover *prover) writtenCollection(call *shimast.Node, name string) *shape {
	build, found := standardLibraryShapes()[name]
	if name != weakMapTypeName && name != weakSetTypeName &&
		(!found || len(call.TypeArguments()) != build.arguments) {
		return nil
	}

	return prover.analyzer.collectionShape(call, name)
}

// entryType is the tuple of the key and the value in the list that a Map is made from, or
// nil. TypeScript infers a tuple for [key, value] only there.
func (prover *prover) entryType(list *shimast.Node) *shape {
	if list.Kind != shimast.KindArrayLiteralExpression {
		entry := prover.elementTypeOf(prover.partType(list))
		if entry == nil || entry.kind != shapeTuple || len(entry.members) != mapMembers {
			return nil
		}

		return entry
	}

	return prover.writtenEntries(list.Elements())
}

// writtenEntries is entryType for the elements of a written list.
func (prover *prover) writtenEntries(elements []*shimast.Node) *shape {
	var keys, stored []*shape

	for _, element := range elements {
		entry := prover.writtenEntry(skipOuter(element))
		if entry == nil {
			return nil
		}

		keys = prover.analyzer.appendAlike(keys, entry.members[keyMember])
		stored = prover.analyzer.appendAlike(stored, entry.members[valueMember])
	}

	if len(keys) == settings.EmptyLength {
		return nil
	}

	return newShape(shapeTuple, mapTypeName, prover.analyzer.unionOf(keys), prover.analyzer.unionOf(stored))
}

// writtenEntry is entryType for one written [key, value].
func (prover *prover) writtenEntry(entry *shimast.Node) *shape {
	if entry.Kind != shimast.KindArrayLiteralExpression || len(entry.Elements()) != mapMembers {
		return nil
	}

	key, value := prover.partType(entry.Elements()[keyMember]), prover.partType(entry.Elements()[valueMember])
	if key == nil || value == nil {
		return nil
	}

	return newShape(shapeTuple, mapTypeName, key, value)
}
