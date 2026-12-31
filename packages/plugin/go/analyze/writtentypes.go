package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// writtenType is the declared type through which an expression can be
// written: read from the annotation of the binding, the field, the element or
// the function it names, because TypeScript drops the condition of a number
// or a string from its own types. It is nil when no annotation shows it.
func (analyzer *Analyzer) writtenType(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		return analyzer.bindingType(analyzer.valueSymbol(expression))
	case shimast.KindThisKeyword:
		return analyzer.receiverType(expression)
	case shimast.KindSuperKeyword:
		return analyzer.extendedType(expression)
	case shimast.KindPropertyAccessExpression:
		return analyzer.typeOfMember(expression)
	case shimast.KindElementAccessExpression:
		return analyzer.typeUnderKey(expression.Expression())
	default:
		return analyzer.computedType(expression)
	}
}

// computedType is writtenType for what an operator or a call gives.
func (analyzer *Analyzer) computedType(expression *shimast.Node) *shape {
	switch expression.Kind {
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return analyzer.eitherType(conditional.WhenTrue, conditional.WhenFalse)
	case shimast.KindBinaryExpression:
		return analyzer.operatorType(expression.AsBinaryExpression())
	case shimast.KindAwaitExpression:
		return analyzer.writtenType(expression.Expression())
	case shimast.KindCallExpression:
		return analyzer.resultType(expression)
	case shimast.KindNewExpression:
		return analyzer.madeType(expression)
	default:
		return nil
	}
}

// typeOfMember is the type of a field, or of a value under the name of a key.
func (analyzer *Analyzer) typeOfMember(access *shimast.Node) *shape {
	symbol := analyzer.valueSymbol(access.Name())
	if declared := analyzer.memberType(symbol); declared != nil {
		return declared
	}

	if symbol != nil && len(symbol.Declarations()) == singleArgument {
		if only := symbol.Declarations()[settings.FirstElement]; only.Kind == shimast.KindSetAccessor {
			return analyzer.argumentShape(only.Parameters()[settings.FirstElement])
		}
	}

	return indexedType(analyzer.writtenType(access.Expression()))
}

// typeUnderKey is the type of the elements of a list, or of the values under the
// keys of an object.
func (analyzer *Analyzer) typeUnderKey(container *shimast.Node) *shape {
	written := analyzer.writtenType(container)
	if element := analyzer.elementType(written); element != nil {
		return element
	}

	if indexed := indexedType(written); indexed != nil {
		return indexed
	}

	return analyzer.givenElementType(container)
}

// operatorType is the type of the value an operator gives back: of its right
// operand, or of either one.
func (analyzer *Analyzer) operatorType(expression *shimast.BinaryExpression) *shape {
	switch expression.OperatorToken.Kind {
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return analyzer.writtenType(expression.Right)
	case shimast.KindQuestionQuestionToken, shimast.KindBarBarToken, shimast.KindAmpersandAmpersandToken,
		shimast.KindQuestionQuestionEqualsToken, shimast.KindBarBarEqualsToken,
		shimast.KindAmpersandAmpersandEqualsToken:
		return analyzer.eitherType(expression.Left, expression.Right)
	default:
		return nil
	}
}

// eitherType is the type of a value that is one of two expressions: a write
// through it is a write through the type of one of them.
func (analyzer *Analyzer) eitherType(first, second *shimast.Node) *shape {
	switch {
	case analyzer.holdsNothing(first):
		return analyzer.writtenType(second)
	case analyzer.holdsNothing(second):
		return analyzer.writtenType(first)
	}

	firstType, secondType := analyzer.writtenType(first), analyzer.writtenType(second)
	if firstType == nil || secondType == nil {
		return nil
	}

	return analyzer.eitherShape([]*shape{firstType, secondType}, analyzer.objectPart)
}

// objectPart is a type without the members of a union that are no objects. No write
// goes through undefined or null: (absent ?? item).price = 1.
func (analyzer *Analyzer) objectPart(declared *shape) *shape {
	if declared.kind != shapeUnion {
		return declared
	}

	objects := slices.DeleteFunc(slices.Clone(declared.members), holdsNoObject)

	switch len(objects) {
	case settings.EmptyLength, len(declared.members):
		return declared
	case singleMember:
		return objects[settings.FirstElement]
	default:
		return analyzer.unionOf(objects)
	}
}

// holdsNothing reports whether an expression gives no object that another name
// can reach: no object at all, or a new empty array.
func (analyzer *Analyzer) holdsNothing(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return !analyzer.isReference(expression) || analyzer.isNewEmpty(expression)
}

// isNewEmpty reports whether an expression makes a list or a collection that is empty and
// names no type. It has no value that a condition speaks of: in items ?? [] only the
// other operand says what the elements are.
func (analyzer *Analyzer) isNewEmpty(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return len(expression.Elements()) == settings.EmptyLength
	case shimast.KindNewExpression:
		class := skipOuter(expression.Expression())

		return len(expression.Arguments()) == settings.EmptyLength &&
			!analyzer.writesTypeArguments(expression) && class.Kind == shimast.KindIdentifier &&
			slices.Contains([]string{arrayTypeName, setTypeName, mapTypeName}, class.Text()) &&
			analyzer.callsStandardLibrary(expression)
	default:
		return false
	}
}

func isEmptyLiteral(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindArrayLiteralExpression && len(expression.Elements()) == settings.EmptyLength
}

// withoutNewEmpty leaves out what is new and empty, unless nothing else is there.
func (analyzer *Analyzer) withoutNewEmpty(expressions []*shimast.Node) []*shimast.Node {
	others := slices.DeleteFunc(slices.Clone(expressions), analyzer.isNewEmpty)
	if len(others) == settings.EmptyLength {
		return expressions
	}

	return others
}

// indexedType is the type of the values under the keys of a Record or an index
// signature, or nil.
func indexedType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)

	return inner.indexed
}

// madeType is the type of a new object: of a class of the project, or of a
// collection whose type arguments are written.
func (analyzer *Analyzer) madeType(expression *shimast.Node) *shape {
	class := skipOuter(expression.Expression())
	if declared := analyzer.classType(analyzer.valueSymbol(class)); declared != nil {
		return declared
	}

	use := analyzer.instantiationOf(expression)

	class = skipOuter(use.Expression())
	if class.Kind != shimast.KindIdentifier || use.TypeArguments() == nil ||
		!analyzer.callsStandardLibrary(expression) {
		return nil
	}

	return analyzer.collectionShape(use, class.Text())
}

// resultType is the declared type of the result of a call of a function of
// the project. A type parameter in it says nothing without the arguments of the call.
func (analyzer *Analyzer) resultType(call *shimast.Node) *shape {
	if analyzer.namesClone(call) {
		return analyzer.writtenType(call.Arguments()[settings.FirstElement])
	}

	declaration := analyzer.projectCallee(call)
	if declaration == nil {
		return analyzer.readType(call)
	}

	returned := analyzer.returnedType(declaration)
	if returned == nil || analyzer.isOpen(returned) {
		return nil
	}

	return analyzer.shapeOf(returned)
}

// readType is the type of what a method of the standard library reads out of a
// Map or an array: a value or an element of it. It is nil for another call.
func (analyzer *Analyzer) readType(call *shimast.Node) *shape {
	callee := skipOuter(call.Expression())
	if !isMemberAccess(callee) || !analyzer.callsStandardLibrary(call) {
		return nil
	}

	method, named := analyzer.accessedName(callee)
	if !named {
		return nil
	}

	container := analyzer.writtenType(callee.Expression())

	switch method {
	case getMethod:
		return mapValueType(container)
	case "at", findMethod, findLastMethod, popMethod, shiftMethod:
		return analyzer.elementType(container)
	default:
		return analyzer.copiedType(container, method)
	}
}

// mapValueType is the type of the values of a Map, or nil.
func mapValueType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	if inner, _ := optionalInner(declared); inner.kind == shapeMap {
		return inner.members[valueMember]
	}

	return nil
}

// memberType is the type of a field: the declared one, or the type of the value
// it is made with.
func (analyzer *Analyzer) memberType(symbol *shimast.Symbol) *shape {
	if declared := analyzer.annotatedType(symbol); declared != nil {
		return declared
	}

	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	return analyzer.writtenTypes.answer(typeQuestion{symbol: symbol, about: memberValue}, func() *shape {
		return analyzer.madeMemberType(symbol)
	})
}

// madeMemberType is the type of the value that a field without a declared type
// is made with.
func (analyzer *Analyzer) madeMemberType(symbol *shimast.Symbol) *shape {
	switch declaration := symbol.ValueDeclaration(); declaration.Kind {
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment:
		if declaration.Initializer() == nil {
			return nil
		}

		return analyzer.writtenType(declaration.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return analyzer.bindingType(analyzer.checker.GetShorthandAssignmentValueSymbol(declaration))
	case shimast.KindVariableDeclaration:
		// The variable of a namespace is read as its member.
		return analyzer.bindingType(symbol)
	default:
		return nil
	}
}

// annotatedType is the type a field is declared with, or nil. The field of a
// union of objects has a declaration in each of them, and its value can have the
// type of any: one without a type leaves it unknown.
func (analyzer *Analyzer) annotatedType(symbol *shimast.Symbol) *shape {
	if symbol == nil {
		return nil
	}

	var declared []*shape

	for _, declaration := range symbol.Declarations() {
		if !isAnnotatedField(declaration) {
			return nil
		}

		if current := analyzer.shapeOf(declaration.Type()); !slices.Contains(declared, current) {
			declared = append(declared, current)
		}
	}

	return analyzer.oneOf(declared)
}

func isAnnotatedField(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindParameter:
		return declaration.Type() != nil
	default:
		return false
	}
}

// oneOf is the type of a value that has one of some types, or nil when there is
// none.
func (analyzer *Analyzer) oneOf(members []*shape) *shape {
	switch len(members) {
	case settings.EmptyLength:
		return nil
	case singleMember:
		return members[settings.FirstElement]
	default:
		return analyzer.unionOf(members)
	}
}

// bindingType is the type of a variable or a parameter: the declared one, or
// the type of the value it is read from.
func (analyzer *Analyzer) bindingType(symbol *shimast.Symbol) *shape {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	return analyzer.writtenTypes.answer(typeQuestion{symbol: symbol, about: variableValue}, func() *shape {
		return analyzer.declarationType(symbol.ValueDeclaration())
	})
}

func (analyzer *Analyzer) declarationType(declaration *shimast.Node) *shape {
	switch {
	case declaration.Kind == shimast.KindBindingElement:
		return analyzer.patternPartType(declaration)
	case declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter:
		return nil
	case declaration.Type() != nil:
		return analyzer.shapeOf(declaration.Type())
	case declaration.Initializer() != nil:
		return analyzer.writtenType(declaration.Initializer())
	case declaration.Parent.Parent != nil && declaration.Parent.Parent.Kind == shimast.KindForOfStatement:
		return analyzer.walkedType(declaration.Parent.Parent.AsForInOrOfStatement().Expression)
	default:
		return nil
	}
}

// patternPartType is the type of a name in a pattern. A default value that is not made
// there and a rest element have a type of their own, which is not followed.
func (analyzer *Analyzer) patternPartType(element *shimast.Node) *shape {
	if standard := element.Initializer(); standard != nil && !analyzer.isNewValue(standard) ||
		element.AsBindingElement().DotDotDotToken != nil {
		return nil
	}

	return analyzer.readPartType(element)
}

// readPartType is the type of the part that a name in a pattern reads, without its default value.
func (analyzer *Analyzer) readPartType(element *shimast.Node) *shape {
	around := analyzer.declarationType(element.Parent.Parent)
	if around == nil {
		return analyzer.givenPartType(element)
	}

	inner, _ := optionalInner(around)
	if element.Parent.Kind == shimast.KindArrayBindingPattern {
		return analyzer.partAt(inner, slices.Index(element.Parent.Elements(), element))
	}

	name, named := analyzer.propertyName(keyOfPart(element))
	if part, found := inner.field(name); named && found {
		return part.shape
	}

	return nil
}

// partAt is the type of the part of a list or a tuple at a position, or nil.
func (analyzer *Analyzer) partAt(whole *shape, position int) *shape {
	if whole.kind == shapeTuple && position < len(whole.members) {
		return whole.members[position]
	}

	return analyzer.elementType(whole)
}

// keyOfPart is the name of the field that a name of a pattern reads.
func keyOfPart(element *shimast.Node) *shimast.Node {
	if key := element.PropertyName(); key != nil {
		return key
	}

	return element.Name()
}

// givenPartType is the type of a name in a pattern that reads a value without a
// declared type: of what the field or the elements are made with.
func (analyzer *Analyzer) givenPartType(element *shimast.Node) *shape {
	source := sourceOfPattern(element.Parent)
	if source == nil {
		return nil
	}

	if element.Parent.Kind == shimast.KindArrayBindingPattern {
		return analyzer.givenElementType(source)
	}

	name, named := analyzer.propertyName(keyOfPart(element))
	if !named {
		return nil
	}

	return analyzer.memberType(analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(source), name))
}

// spreadType is the type of the elements of a list that is spread, or nil. The
// function that is passed to map declares the type of its elements.
func (analyzer *Analyzer) spreadType(list *shimast.Node) *shape {
	if element := analyzer.elementType(analyzer.writtenType(list)); element != nil {
		return element
	}

	list = skipOuter(list)
	if list.Kind != shimast.KindCallExpression || len(list.Arguments()) != singleArgument ||
		!analyzer.callsStandardLibrary(list) {
		return analyzer.givenElementType(list)
	}

	method, named := analyzer.accessedName(list.Expression())
	callback := list.Arguments()[settings.FirstElement]

	if !named || method != mapMethod || !isCallback(callback) || callback.Type() == nil {
		return nil
	}

	return analyzer.shapeOf(callback.Type())
}

// givenElementType is the type of the elements that an array literal is made
// with, also under the name of a constant, or nil.
func (analyzer *Analyzer) givenElementType(list *shimast.Node) *shape {
	list = skipOuter(list)
	if list.Kind != shimast.KindIdentifier {
		return analyzer.listedElementType(list)
	}

	symbol := analyzer.valueSymbol(list)

	initializer := constantInitializer(symbol)
	if initializer == nil {
		return nil
	}

	return analyzer.writtenTypes.answer(typeQuestion{symbol: symbol, about: constantElements}, func() *shape {
		return analyzer.listedElementType(skipOuter(initializer))
	})
}

// listedElementType is the type of the elements of an array literal, or nil.
func (analyzer *Analyzer) listedElementType(list *shimast.Node) *shape {
	if list.Kind != shimast.KindArrayLiteralExpression || len(list.Elements()) == settings.EmptyLength {
		return nil
	}

	members := make([]*shape, settings.EmptyLength, len(list.Elements()))
	for _, element := range list.Elements() {
		members = append(members, analyzer.writtenType(element))
	}

	return analyzer.eitherShape(members, sameShape)
}

// elementType is the type of the elements of an array or a Set, or nil.
func (analyzer *Analyzer) elementType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)

	switch inner.kind {
	case shapeArray, shapeSet:
		return inner.element()
	case shapeUnion:
		return analyzer.eitherShape(inner.members, analyzer.elementType)
	default:
		return nil
	}
}

// eitherShape is the type of a part of a value that has one of some types, or
// nil when one of them does not show the part.
func (analyzer *Analyzer) eitherShape(members []*shape, partOf func(declared *shape) *shape) *shape {
	var parts []*shape

	for _, member := range members {
		part := partOf(member)
		if part == nil {
			return nil
		}

		if !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}

	if len(parts) == singleMember {
		return parts[elementMember]
	}

	return analyzer.eitherOf(parts)
}

// eitherOf is the union of some types. The walk of a loop ends when nothing is
// new, so the same types give the same shape.
func (analyzer *Analyzer) eitherOf(parts []*shape) *shape {
	first := parts[elementMember]
	for _, known := range analyzer.eitherShapes[first] {
		if slices.Equal(known.members, parts) {
			return known
		}
	}

	names := make([]string, settings.EmptyLength, len(parts))
	for _, part := range parts {
		names = append(names, part.name)
	}

	either := newShape(shapeUnion, strings.Join(names, " | "), parts...)
	analyzer.eitherShapes[first] = append(analyzer.eitherShapes[first], either)

	return either
}

// receiverType is the type of this in a member of a class or of an object literal, or nil.
func (analyzer *Analyzer) receiverType(this *shimast.Node) *shape {
	owner := thisOwner(this)
	if owner == nil {
		return nil
	}

	if stated := statedThis(owner); stated != nil {
		return analyzer.shapeOf(stated.Type())
	}

	return analyzer.memberOwnerType(owner.Parent)
}

// extendedType is the type of super in a class that extends a collection of the
// standard library, or nil.
func (analyzer *Analyzer) extendedType(super *shimast.Node) *shape {
	owner := thisOwner(super)
	if owner == nil || owner.Parent == nil || !isClass(owner.Parent) {
		return nil
	}

	clauses := owner.Parent.ClassLikeData().HeritageClauses
	if clauses == nil {
		return nil
	}

	bases := extendedTypes(clauses.Nodes)

	index := slices.IndexFunc(bases, func(base *shimast.Node) bool {
		return base.TypeArguments() != nil && base.Expression().Kind == shimast.KindIdentifier
	})
	if index < settings.EmptyLength {
		return nil
	}

	base := bases[index]
	if _, found := analyzer.classShapes[base]; !found {
		analyzer.classShapes[base] = analyzer.collectionShape(base, base.Expression().Text())
	}

	return analyzer.classShapes[base]
}

func (analyzer *Analyzer) classType(symbol *shimast.Symbol) *shape {
	if symbol == nil || symbol.ValueDeclaration() == nil || !isClass(symbol.ValueDeclaration()) ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	return analyzer.privateClassShape(symbol.ValueDeclaration())
}

// fillOwner fills the type of the objects of a class or an interface, as its members see
// them, from its declarations.
func (analyzer *Analyzer) fillOwner(owner *shimast.Node, declarations []*shimast.Node) *shape {
	resolved := newShape(shapeObject, thisKeyword)
	resolved.declaration = owner
	analyzer.classShapes[owner] = resolved

	return analyzer.whole(func() *shape {
		analyzer.within(nil, func() { analyzer.fillFields(resolved, declarations) })

		return resolved
	})
}

// privateClassShape is the type of the objects of a class with the fields that only
// the class sees: its methods write them, too.
func (analyzer *Analyzer) privateClassShape(class *shimast.Node) *shape {
	if known, found := analyzer.classShapes[class]; found {
		return known
	}

	resolved := analyzer.fillOwner(class, []*shimast.Node{class})

	for _, member := range class.Members() {
		if isInstanceField(member) && member.Name().Kind == shimast.KindPrivateIdentifier {
			resolved.fields = append(resolved.fields, &field{
				name: member.Name().Text(), shape: analyzer.shapeOf(member.Type()), optional: false, readonly: false,
				method: false, private: true, numeric: false, computed: false, inferred: false,
			})
		}
	}

	return resolved
}

// keepsConditions reports whether no write that a reference of type held
// allows can break a condition of a value of type relied, wherever the one
// can hold a part of the other. A type that is not known can break it.
func (analyzer *Analyzer) keepsConditions(held, relied *shape) bool {
	if relied != nil && !analyzer.hasConditions(relied) &&
		!slices.ContainsFunc(analyzer.objectsIn(relied), analyzer.hasConditions) {
		return true
	}

	return held != nil && relied != nil &&
		!slices.ContainsFunc(analyzer.objectsIn(held), func(target *shape) bool {
			return analyzer.writeBreaks(target, relied)
		})
}

// keepsConditionsOf is keepsConditions for two references that reach a value of
// type value. What it can be decides more than the two types do: a value with a
// price and a name can stand where only the price is asked for and where only
// the name is, and an item cannot stand where a cart is, although a cart whose
// fields can all be absent asks for nothing that an item lacks.
func (analyzer *Analyzer) keepsConditionsOf(value, held, relied *shape) bool {
	if value == nil || held == nil || relied == nil {
		return analyzer.keepsConditions(held, relied)
	}

	value, _ = optionalInner(value)
	sources := slices.DeleteFunc(slices.Clone(analyzer.objectsIn(relied)), func(source *shape) bool {
		return !analyzer.hasConditions(source)
	})

	if len(sources) == settings.EmptyLength {
		return true
	}

	return !slices.ContainsFunc(analyzer.objectsIn(held), func(target *shape) bool {
		return slices.ContainsFunc(sources, func(source *shape) bool {
			return analyzer.breaksAs(value, target, source)
		})
	})
}

// breaksAs reports whether a write to an object of type target can break a
// condition of one of type source when a value can be, or have in it, both.
func (analyzer *Analyzer) breaksAs(value, target, source *shape) bool {
	return analyzer.breaksTogether(isPlainObject(target) && isPlainObject(source) &&
		fits(value, target) && fits(value, source), target, source)
}

// breaksTogether is breaksAs, where fitting says that the value has the fields of both.
func (analyzer *Analyzer) breaksTogether(fitting bool, target, source *shape) bool {
	switch {
	case !isPlainObject(target) || !isPlainObject(source):
		return analyzer.hasConditions(source) && analyzer.writeBreaks(target, source)
	case fitting:
		return !analyzer.preservesShown(target, source)
	default:
		return !areUnrelated(target, source) && analyzer.weakerName(target, source)
	}
}

// fits reports whether a value of a type can stand where an object with some
// fields is asked for. A type that is no object, no list and no collection does
// not show it.
func fits(value, asked *shape) bool {
	switch value.kind {
	case shapeObject:
		return value.indexed != nil || hasRequiredFields(value, asked)
	case shapeArray, shapeTuple, shapeMap, shapeSet, shapeFunction:
		return false
	default:
		return true
	}
}

// isPlainObject reports whether a type shows the fields of an object, and
// nothing more under other keys.
func isPlainObject(declared *shape) bool {
	return declared.kind == shapeObject && declared.indexed == nil
}

// areUnrelated reports whether the compiler refuses an object of one type where
// the other one is asked for, although no required field is missing: every field
// of the other one can be absent, and the two have no field in common.
func areUnrelated(first, second *shape) bool {
	return (isWeakType(first) || isWeakType(second)) && !slices.ContainsFunc(first.fields, func(current *field) bool {
		_, found := second.field(current.name)

		return found
	})
}

// isWeakType reports whether an object type has fields, and all of them can be
// absent.
func isWeakType(declared *shape) bool {
	return len(declared.fields) > settings.EmptyLength &&
		all(declared.fields, func(current *field) bool { return current.optional })
}

// writeBreaks reports whether a write to an object of type target can break a
// condition of an object that a value of type relied holds. A function writes
// what it captures, which has holders of its own, and an object of a class
// outside the project is no object of the project.
func (analyzer *Analyzer) writeBreaks(target, relied *shape) bool {
	if target.indexed != nil {
		return slices.ContainsFunc(analyzer.objectsIn(relied), func(source *shape) bool {
			return analyzer.weakerIndexed(target, source)
		})
	}

	switch target.kind {
	case shapeFunction:
		return false
	case shapeObject, shapeArray, shapeMap, shapeSet, shapeTuple:
		return slices.ContainsFunc(analyzer.objectsIn(relied), func(source *shape) bool {
			return analyzer.weakerIndexed(target, source)
		})
	default:
		return !target.outside && !target.fixed
	}
}

// weakerIndexed is weakerName for two types of which one can be a Record or
// have an index signature: every key of it can be a field of the other one.
func (analyzer *Analyzer) weakerIndexed(target, source *shape) bool {
	if target.indexed == nil && source.indexed == nil {
		return analyzer.weakerName(target, source)
	}

	if target.indexed == nil && target.kind != shapeObject || source.indexed == nil && source.kind != shapeObject {
		return false
	}

	pairs := indexedPairs(target, source)

	return all(pairs, func(pair shapePair) bool { return canBeInOnePlace(pair.target, pair.source) }) &&
		slices.ContainsFunc(pairs, func(pair shapePair) bool {
			return !analyzer.preservesShown(pair.target, pair.source)
		})
}

// indexedPairs are the types that two object types have for the same place. A
// field that one of them does not show is no pair.
func indexedPairs(target, source *shape) []shapePair {
	var pairs []shapePair

	for _, sourceField := range source.fields {
		if targetField, found := target.field(sourceField.name); found {
			pairs = append(pairs, shapePair{target: targetField.shape, source: sourceField.shape})
		} else if target.indexed != nil {
			pairs = append(pairs, shapePair{target: target.indexed, source: sourceField.shape})
		}
	}

	if source.indexed == nil {
		return pairs
	}

	if target.indexed != nil {
		pairs = append(pairs, shapePair{target: target.indexed, source: source.indexed})
	}

	return append(pairs, pairsUnderKeys(target, source)...)
}

// pairsUnderKeys are the fields of a type that the keys of another type can
// name, each with the type of the values under those keys.
func pairsUnderKeys(target, source *shape) []shapePair {
	var pairs []shapePair

	for _, targetField := range target.fields {
		if _, found := source.field(targetField.name); !found {
			pairs = append(pairs, shapePair{target: targetField.shape, source: source.indexed})
		}
	}

	return pairs
}

// canBeInOnePlace reports whether a value can have both types.
func canBeInOnePlace(first, second *shape) bool {
	first, _ = optionalInner(first)
	second, _ = optionalInner(second)

	return first.kind == second.kind || first.isList() && second.isList() ||
		!isStructural(first) || !isStructural(second)
}

// isStructural reports whether the kind of a type says what its values are.
func isStructural(declared *shape) bool {
	return declared.kind == shapeScalar || declared.kind == shapeObject || declared.isList()
}

// writesReadonlyPart is writesReadonly for a place that holds a value or a part of it:
// an element of a list, or an object that a union can be.
func (analyzer *Analyzer) writesReadonlyPart(held, given *shape) bool {
	if writesReadonly(held, given, map[shapePair]bool{}) {
		return true
	}

	if held == nil || given == nil {
		return false
	}

	return slices.ContainsFunc(analyzer.heldParts(held, given), func(target *shape) bool {
		return slices.ContainsFunc(analyzer.objectsIn(given), func(source *shape) bool {
			return canBeOneObject(target, source) && writesReadonly(target, source, map[shapePair]bool{})
		})
	})
}

// heldParts are the types in a place that can hold a value or a part of it. In a place of
// the same type each part of the value stands at the place of that part.
func (analyzer *Analyzer) heldParts(held, given *shape) []*shape {
	if held == given || held.declaration != nil && held.declaration == given.declaration && held.name == given.name {
		return []*shape{held}
	}

	return analyzer.objectsIn(held)
}

// writesReadonly reports whether a place of type held allows a write that a
// parameter of type given does not: a readonly field or element of the one can
// be written in the other. The parameter type does not show the conditions the
// argument has there.
func writesReadonly(held, given *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: held, source: given}
	if held == given || given == nil || seen[pair] {
		return false
	}

	if held == nil {
		return true
	}

	seen[pair] = true
	heldInner, _ := optionalInner(held)
	givenInner, _ := optionalInner(given)

	if heldInner.kind == shapeAnything {
		return !heldInner.outside && !heldInner.fixed
	}

	return writesReadonlyInner(heldInner, givenInner, seen)
}

// writesReadonlyInner is writesReadonly for two types that are not optional.
func writesReadonlyInner(held, given *shape, seen map[shapePair]bool) bool {
	switch {
	case held.kind == shapeUnion || given.kind == shapeUnion:
		return writesReadonlyAlternative(held, given, seen)
	case held.kind != given.kind:
		return isObjectType(held) && isObjectType(given) && !areDistinct(held, given)
	default:
		return writesReadonlyParts(held, given, seen)
	}
}

// writesReadonlyAlternative is writesReadonly for two types of which one is a union: some
// object that both can be is written.
func writesReadonlyAlternative(held, given *shape, seen map[shapePair]bool) bool {
	return slices.ContainsFunc(alternativesOf(held), func(target *shape) bool {
		return slices.ContainsFunc(alternativesOf(given), func(source *shape) bool {
			return canBeOneObject(target, source) && writesReadonly(target, source, seen)
		})
	})
}

// isObjectType reports whether a type has the parts of an object: its fields, its elements
// or its entries. Two such types of different kinds are not compared part by part.
func isObjectType(declared *shape) bool {
	return declared.kind == shapeObject || declared.isList() || declared.kind == shapeMap || declared.kind == shapeSet
}

// alternativesOf are the members of a union, or the type itself.
func alternativesOf(declared *shape) []*shape {
	if declared.kind == shapeUnion {
		return declared.members
	}

	return []*shape{declared}
}

// writesReadonlyParts is writesReadonly for the parts of two types of one kind.
func writesReadonlyParts(held, given *shape, seen map[shapePair]bool) bool {
	if held.kind == shapeObject {
		return writesReadonlyField(held, given, seen)
	}

	if !isObjectType(held) {
		return false
	}

	if given.readonly && !held.readonly {
		return true
	}

	for index := range min(len(held.members), len(given.members)) {
		if writesReadonly(held.members[index], given.members[index], seen) {
			return true
		}
	}

	return false
}

// writesReadonlyField is writesReadonlyParts for two object types.
func writesReadonlyField(held, given *shape, seen map[shapePair]bool) bool {
	if held.indexed != nil && given.indexed != nil &&
		(held.writableKeys && !given.writableKeys || writesReadonly(held.indexed, given.indexed, seen)) {
		return true
	}

	return slices.ContainsFunc(given.fields, func(givenField *field) bool {
		heldField, found := held.field(givenField.name)

		return found && (givenField.readonly && !heldField.readonly ||
			writesReadonly(heldField.shape, givenField.shape, seen))
	})
}

// placedType is the type of the elements an array method or a method of a
// collection stores its argument at index in, or nil.
func (analyzer *Analyzer) placedType(container *shimast.Node, index int) *shape {
	declared := analyzer.writtenType(container)
	if declared == nil {
		return nil
	}

	inner, _ := optionalInner(declared)
	if inner.kind == shapeMap {
		return inner.members[min(index, valueMember)]
	}

	return analyzer.elementType(inner)
}
