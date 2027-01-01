package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// handedPart is one of the values from which an expression has its own value.
type handedPart struct {
	// value is an expression, a function whose results are meant, or a declaration whose value is.
	value *shimast.Node
	// place is the access or the pattern that reads a field, or the variable that chooses an element.
	place *shimast.Node
	name  string
	kind  handedKind
	// isCertain says that the object of a field was there when the field was read.
	isCertain bool
}

type handedKind int

const (
	// handsValue says that the value itself is given.
	handsValue handedKind = iota
	// handsElements says that an element of a list is given, or a new list of its elements.
	handsElements
	// handsField says that the field with the name is given.
	handsField
	// handsResults says that a method gives what its callback gives for the elements of a list.
	handsResults
	// handsSpreadResults says that a method gives the elements of the lists that its callback gives.
	handsSpreadResults
	// handsNothing says that the value has no parts: undefined, null, an empty list, or the
	// left side of && where the right one does not run.
	handsNothing
)

// handedParts are all values from which an expression has its own value: its objects are these
// objects, their parts, or new lists of them. Both searches ask it, so a form of the language or a
// method of the library stands here alone.
type handedParts struct {
	// condition chooses one of the parts when isChoice is set. Otherwise all of them are given.
	condition *shimast.Node
	// unknown is a value whose elements are given, although it is not known to be a list.
	unknown  *shimast.Node
	all      []handedPart
	isChoice bool
	// isList says that a new list holds the values.
	isList bool
}

func allOf(sources ...handedPart) *handedParts {
	return &handedParts{condition: nil, unknown: nil, all: sources, isChoice: false, isList: false}
}

func unknownElements(list *shimast.Node) *handedParts {
	return &handedParts{condition: nil, unknown: list, all: nil, isChoice: false, isList: false}
}

func partHanded(kind handedKind, value *shimast.Node) handedPart {
	return handedPart{value: value, place: nil, name: "", kind: kind, isCertain: false}
}

// handedBy is an expression that stands for its own value.
func (found *structures) handedBy(value *shimast.Node) handedPart {
	if found.hasNoParts(value) {
		return partHanded(handsNothing, value)
	}

	return partHanded(handsValue, value)
}

// choiceOf is a value that is one of two.
func (*structures) choiceOf(condition *shimast.Node, first, second handedPart) *handedParts {
	return &handedParts{
		condition: condition, unknown: nil, all: []handedPart{first, second}, isChoice: true, isList: false,
	}
}

// handedIn are the parts of an expression, or nil when it is none of the forms that only hand
// on what others made.
func (found *structures) handedIn(expression *shimast.Node) *handedParts {
	switch expression.Kind {
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return found.choiceOf(choice.Condition, found.handedBy(choice.WhenTrue), found.handedBy(choice.WhenFalse))
	case shimast.KindBinaryExpression:
		return found.handedOfOperator(expression.AsBinaryExpression())
	case shimast.KindArrayLiteralExpression:
		return found.handedOfList(expression.Elements())
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return found.handedOfAccess(expression)
	case shimast.KindCallExpression:
		return found.handedOfCall(expression)
	default:
		return nil
	}
}

// sourcesOfOperator are the operands that an operator gives. The right side of || and ?? stands in
// for a left side that is missing or empty, so a side without parts adds nothing. No value for
// which && gives its left side is an object
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-binary-logical-operators).
func (found *structures) handedOfOperator(operation *shimast.BinaryExpression) *handedParts {
	switch operation.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		return found.withStandIn(found.handedBy(operation.Left), operation.Right)
	case shimast.KindAmpersandAmpersandToken:
		return found.choiceOf(operation.Left, partHanded(handsNothing, operation.Left), found.handedBy(operation.Right))
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return allOf(found.handedBy(operation.Right))
	default:
		return nil
	}
}

// withStandIn are the sources of a value and of the one that stands in for it when it is missing.
func (found *structures) withStandIn(first handedPart, standIn *shimast.Node) *handedParts {
	second := found.handedBy(standIn)

	switch handsNothing {
	case second.kind:
		return allOf(first)
	case first.kind:
		return allOf(second)
	default:
		return found.choiceOf(nil, first, second)
	}
}

// handedOfList are the parts of a list that is written with its elements.
func (found *structures) handedOfList(elements []*shimast.Node) *handedParts {
	sources := allOf()
	sources.isList = true

	for _, element := range elements {
		if isSpread(element) {
			sources = sources.and(found.iterated(element.Expression()))
		} else if element.Kind != shimast.KindOmittedExpression {
			sources.all = append(sources.all, found.handedBy(element))
		}
	}

	return sources
}

// and joins the parts of a further value that is given too.
func (sources *handedParts) and(others *handedParts) *handedParts {
	sources.all, sources.isList = append(sources.all, others.all...), sources.isList || others.isList

	if sources.unknown == nil {
		sources.unknown = others.unknown
	}

	return sources
}

// elementsOf are the elements of a list.
func (found *structures) elementsOf(list *shimast.Node) *handedParts {
	if !found.isPlainArray(list) && found.madeSet(found.analyzer.variableOf(list)) == nil {
		return unknownElements(list)
	}

	return allOf(partHanded(handsElements, list))
}

// iterated are the values that a loop or a spread gets from an expression. An iterator or a set
// that is made in place gives the elements of its list
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-createarrayiterator). A pair of a
// place and an element is a list with this element.
func (found *structures) iterated(iterable *shimast.Node) *handedParts {
	made := skipOuter(iterable)

	switch {
	case found.isPlainArray(iterable):
	case made.Kind == shimast.KindCallExpression && len(made.Arguments()) == settings.EmptyLength:
		callee := skipOuter(made.Expression())
		if callee.Kind == shimast.KindPropertyAccessExpression && found.isPlainArray(callee.Expression()) &&
			slices.Contains([]string{valuesMethod, entriesMethod}, callee.Name().Text()) {
			return found.elementsOf(callee.Expression())
		}
	case found.makesSet(made):
		if len(made.Arguments()) == settings.EmptyLength {
			return allOf()
		}

		return found.iterated(made.Arguments()[settings.FirstArgument])
	default:
	}

	return found.elementsOf(iterable)
}

// makesSet reports whether an expression is new Set(list) with the class of the library.
func (found *structures) makesSet(made *shimast.Node) bool {
	return made.Kind == shimast.KindNewExpression && len(made.Arguments()) <= singleArgument &&
		!slices.ContainsFunc(made.Arguments(), isSpread) && found.isLibraryObject(made.Expression(), setTypeName)
}

// isLibraryObject reports whether an expression names an object of the library that the program
// leaves as it is.
func (found *structures) isLibraryObject(object *shimast.Node, name string) bool {
	object = skipOuter(object)

	return accessedNameIsOf(object, name) && found.analyzer.isGlobalLibrary(object) && !found.analyzer.givesGlobal(name)
}

// handedOfAccess are the parts of a field or of an element.
func (found *structures) handedOfAccess(access *shimast.Node) *handedParts {
	analyzer := found.analyzer

	if analyzer.readsElement(access) {
		index := analyzer.indexOf(access.AsElementAccessExpression().ArgumentExpression)

		return found.elementsOf(access.Expression()).at(index)
	}

	name, isKnown := analyzer.accessedName(access)
	if !isKnown || !found.isPart(found.memberSymbol(access, name), name) {
		return nil
	}

	if literal := found.literalOf(access.Expression()); literal != nil {
		return found.memberOf(literal, name)
	}

	// undefined?.next is undefined again, which is not lower.
	return allOf(handedPart{
		value: access.Expression(), place: access, name: name, kind: handsField,
		isCertain: access.Flags&shimast.NodeFlagsOptionalChain == noFlags,
	})
}

// at notes the variable that chooses the element.
func (sources *handedParts) at(index *shimast.Node) *handedParts {
	for position := range sources.all {
		sources.all[position].place = index
	}

	return sources
}

// indexOf is the declaration of the variable that a key names, or nil.
func (analyzer *Analyzer) indexOf(key *shimast.Node) *shimast.Node {
	index := analyzer.variableOf(key)
	if index == nil {
		return nil
	}

	return index.ValueDeclaration()
}

// handedOfCall are the parts of what a function of the library gives, or nil.
func (found *structures) handedOfCall(call *shimast.Node) *handedParts {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	object, name := callee.Expression(), callee.Name().Text()

	switch {
	case found.isPlainArray(object):
		return found.handedOfMethod(call, object, name)
	case name == "of" && found.isLibraryObject(object, arrayTypeName):
		return found.handedOfList(call.Arguments())
	case slices.ContainsFunc(call.Arguments(), isSpread):
		return nil
	case found.isLibraryObject(object, arrayTypeName):
		return found.handedOfNewList(call, name)
	case found.isLibraryObject(object, objectTypeName) && len(call.Arguments()) == singleArgument:
		return found.handedOfObject(call.Arguments()[settings.FirstArgument], name)
	default:
		return nil
	}
}

// handedOfMethod are the parts of what a method of an array gives: an element, a new list or the
// list itself
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-properties-of-the-array-prototype-object).
func (found *structures) handedOfMethod(call, list *shimast.Node, name string) *handedParts {
	switch {
	case name == "at" && len(call.Arguments()) == singleArgument:
		return found.elementsOf(list).at(found.analyzer.indexOf(call.Arguments()[settings.FirstArgument]))
	case slices.Contains(slices.Concat(listsOfParts(), partsOfLists(), listsInPlace()), name):
		return found.elementsOf(list)
	case name == concatMethod:
		return found.elementsOf(list).and(found.handedOfList(call.Arguments()))
	case name == withMethod || name == toSplicedMethod:
		return found.elementsOf(list).and(found.handedOfReplaced(call, name))
	default:
		return found.handedOfCallback(call, name)
	}
}

// handedOfCallback is what a method gives that makes its value from the results of a callback.
func (found *structures) handedOfCallback(call *shimast.Node, method string) *handedParts {
	switch {
	case method == mapMethod || method == flatMapMethod:
		return found.resultsOf(call)
	case isReducing(method) && len(call.Arguments()) == elementAndIndex:
		return found.resultsOf(call).and(allOf(found.handedBy(call.Arguments()[settings.SecondArgument])))
	default:
		return nil
	}
}

func isReducing(method string) bool { return method == reduceMethod || method == reduceRightMethod }

// handedOfReplaced are the values that take the place of others in the list of with and toSpliced.
func (found *structures) handedOfReplaced(call *shimast.Node, name string) *handedParts {
	if slices.ContainsFunc(call.Arguments(), isSpread) {
		return unknownElements(call)
	}

	return found.handedOfList(argumentsBehind(call, name))
}

// listsInPlace give the elements of the array that they are called on in another order, or without
// the lists around them.
func listsInPlace() []string {
	return []string{sortMethod, reverseMethod, flatMethod, spliceMethod}
}

// argumentsBehind are the values that a method puts into its new list: they stand behind the place,
// and behind the number of elements that go.
func argumentsBehind(call *shimast.Node, method string) []*shimast.Node {
	const placeAndNumber = 2

	first := placeAndNumber
	if method == withMethod {
		first = singleArgument
	}

	return call.Arguments()[min(first, len(call.Arguments())):]
}

// resultsOf are the values that the callback of a method gives.
func (found *structures) resultsOf(call *shimast.Node) *handedParts {
	given := found.callbackCall(call)
	if given == nil {
		return unknownElements(call)
	}

	callback := found.functionGiven(given.callback)
	if callback == nil {
		return unknownElements(call)
	}

	if accessedName(skipOuter(call.Expression())).Text() == flatMapMethod {
		return allOf(partHanded(handsSpreadResults, callback))
	}

	return allOf(partHanded(handsResults, callback))
}

// functionGiven is the function that a callback names or is, or nil.
func (found *structures) functionGiven(callback *shimast.Node) *shimast.Node {
	callback = skipOuter(callback)
	if callback.Kind == shimast.KindIdentifier {
		return found.analyzer.functionOfSymbol(found.analyzer.valueSymbol(callback))
	}

	return callback
}

// handedOfNewList is what the list of Array.from holds.
func (found *structures) handedOfNewList(call *shimast.Node, name string) *handedParts {
	arguments := call.Arguments()

	switch {
	case name == fromMethod && len(arguments) == singleArgument:
		return found.iterated(arguments[settings.FirstArgument])
	case name == fromMethod && len(arguments) == elementAndIndex:
		if callback := found.functionGiven(arguments[settings.SecondArgument]); callback != nil {
			return allOf(partHanded(handsResults, callback))
		}

		return unknownElements(call)
	default:
		return nil
	}
}

// handedOfObject is what a function of Object gives for one object: this object itself, or every
// field that it has of its own, for a list the elements and what was put beside them.
func (found *structures) handedOfObject(object *shimast.Node, name string) *handedParts {
	switch {
	case slices.Contains([]string{"freeze", "seal", "preventExtensions"}, name):
		return allOf(found.handedBy(object))
	case (name == valuesMethod || name == entriesMethod) && found.literalOf(object) != nil:
		return found.handedOfMembers(found.literalOf(object))
	case name == valuesMethod || name == entriesMethod:
		// A list is as high as its highest element.
		return allOf(handedPart{
			value: object, place: object, name: everyField, kind: handsField,
			isCertain: !found.analyzer.mayHoldList(found.analyzer.checker.GetTypeAtLocation(object)),
		})
	default:
		return nil
	}
}

// handedOfMembers are the values of the fields of a literal, or nil when one of them has code of its own.
func (found *structures) handedOfMembers(literal *shimast.Node) *handedParts {
	members := allOf()
	members.isList = true

	for _, property := range literal.Properties() {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			members.all = append(members.all, found.handedBy(property.Initializer()))
		case shimast.KindShorthandPropertyAssignment:
			members.all = append(members.all, found.handedBy(property.Name()))
		case shimast.KindSpreadAssignment:
			spread := found.handedOfSpread(property.Expression())
			if spread == nil {
				return nil
			}

			members.all = append(members.all, spread...)
		default:
			return nil
		}
	}

	return members
}

// handedOfSpread are the values of the fields that a literal gets from another object, or nil.
func (found *structures) handedOfSpread(object *shimast.Node) []handedPart {
	literal := found.literalOf(object)
	if literal == nil {
		return []handedPart{{value: object, place: object, name: everyField, kind: handsField, isCertain: false}}
	}

	members := found.handedOfMembers(literal)
	if members == nil {
		return nil
	}

	return members.all
}

// handedOfDeclaration are the parts of the value that a declaration gives its variable, or that
// its pattern takes apart. It is nil when code gives the value that the declaration does not name.
func (found *structures) handedOfDeclaration(declaration *shimast.Node) *handedParts {
	switch declaration.Kind {
	case shimast.KindVariableDeclaration:
		return found.handedOfVariable(declaration)
	case shimast.KindBindingElement:
		return found.handedOfBinding(declaration)
	default:
		return nil
	}
}

// handedOfVariable are the parts of the first value of a variable. One without a value has
// undefined, and for...in gives a text.
func (found *structures) handedOfVariable(declaration *shimast.Node) *handedParts {
	loop := declaration.Parent.Parent

	switch {
	case declaration.Initializer() != nil:
		return allOf(found.handedBy(declaration.Initializer()))
	case loop.Kind != shimast.KindForOfStatement || loop.Initializer() != declaration.Parent:
		return allOf()
	case loop.AsForInOrOfStatement().AwaitModifier != nil:
		// The elements can be objects that stand for others, and no field leads to these.
		return nil
	default:
		return found.iterated(loop.Expression()).at(declaration)
	}
}

// handedOfBinding are the parts of what an element of a pattern reads: a field by its name, an
// element, or with ... an object that has only fields of the other one. A default stands in for a
// missing value.
func (found *structures) handedOfBinding(element *shimast.Node) *handedParts {
	binding, source := element.AsBindingElement(), element.Parent.Parent
	read := partHanded(handsValue, source)

	switch {
	case element.Parent.Kind == shimast.KindArrayBindingPattern && !found.takesList(element.Parent):
		return unknownElements(element.Parent)
	case element.Parent.Kind == shimast.KindArrayBindingPattern:
		read.kind = handsElements
	case binding.DotDotDotToken == nil:
		name, isKnown := found.bindingName(element)
		if !isKnown || !found.isPart(found.bindingSymbol(element), name) {
			return nil
		}

		read = handedPart{value: source, place: element, name: name, kind: handsField, isCertain: true}
	default:
	}

	if binding.Initializer == nil {
		return allOf(read)
	}

	return found.withStandIn(read, binding.Initializer)
}

// takesList reports whether a pattern takes an array apart, and nothing changes how it is read.
func (found *structures) takesList(pattern *shimast.Node) bool {
	return found.analyzer.isAlwaysList(found.analyzer.checker.GetTypeAtLocation(pattern)) &&
		found.analyzer.searchListReplacements().changed == ""
}

// isDeclaration reports whether a source is a declaration that stands for the value it gets.
func isDeclaration(node *shimast.Node) bool {
	return node.Kind == shimast.KindVariableDeclaration || node.Kind == shimast.KindBindingElement ||
		node.Kind == shimast.KindParameter
}
