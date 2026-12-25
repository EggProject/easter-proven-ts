package analyze

import (
	"fmt"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The declaration of a field or a method of a generic type names type
// parameters, and the declaration of a field of a mapped type is that of the type
// it is made from. What the field is, is known only from the type of the object
// that the field is written to or the method is called on: value of a
// Box<PositiveNumber> is a PositiveNumber.

// fieldType is the type of the field that an access names, or nil when it
// depends on the type of an object that the plugin does not follow.
func (prover *prover) fieldType(name *shimast.Node) *shape {
	if name.Parent.Kind == shimast.KindElementAccessExpression && !isLiteralKey(name) {
		return prover.typeUnderKey(name)
	}

	if isMemberAccess(name.Parent) {
		if declared := prover.memberOf(prover.objectType(name.Parent.Expression()), name.Text()); declared != nil {
			return declared
		}
	}

	return prover.writtenType(name, prover.symbolOf(name))
}

// typeUnderKey is the type of what is written under a key that is computed: that
// of every field, or of every position of a tuple, that the key can name.
func (prover *prover) typeUnderKey(key *shimast.Node) *shape {
	container := prover.objectType(key.Parent.Expression())
	if container == nil {
		return prover.writtenTypeUnder(key)
	}

	names, known := namesOfType(prover.analyzer.checker.GetTypeAtLocation(key))
	if !known {
		names = prover.analyzer.namesIn(container)
	}

	declared := []*shape{anythingShape()}

	for _, name := range names {
		if member := prover.memberOf(container, name); member != nil {
			declared = append(declared, member)
		}
	}

	return prover.analyzer.intersectionOf(declared)
}

// writtenTypeUnder is what typeUnderKey is for this, and for an object that is
// not followed: the declarations of the fields say it, and it is nil when they
// do not.
func (prover *prover) writtenTypeUnder(key *shimast.Node) *shape {
	names, known := namesOfType(prover.analyzer.checker.GetTypeAtLocation(key))
	declared := []*shape{anythingShape()}

	for _, property := range prover.analyzer.checker.GetPropertiesOfType(
		prover.analyzer.checker.GetApparentType(prover.analyzer.checker.GetTypeAtLocation(key.Parent.Expression())),
	) {
		if known && !slices.Contains(names, property.Name()) {
			continue
		}

		written := prover.writtenType(key, property)
		if written == nil {
			return nil
		}

		declared = append(declared, written)
	}

	return prover.analyzer.intersectionOf(declared)
}

// namesOfType are the names that the type of a key says, or false when it can be
// any name.
func namesOfType(key *shimchecker.Type) ([]string, bool) {
	const literal = shimchecker.TypeFlagsStringLiteral | shimchecker.TypeFlagsNumberLiteral

	switch flags := key.Flags(); {
	case flags&literal != noFlags:
		return []string{fmt.Sprint(key.AsLiteralType().Value())}, true
	case flags&shimchecker.TypeFlagsESSymbolLike != noFlags:
		return nil, true
	case flags&shimchecker.TypeFlagsUnion == noFlags:
		return nil, false
	}

	var names []string

	for _, member := range key.Types() {
		added, known := namesOfType(member)
		if !known {
			return nil, false
		}

		names = append(names, added...)
	}

	return names, true
}

// namesIn are the names of all fields of a type, and of the positions of a tuple.
func (analyzer *Analyzer) namesIn(container *shape) []string {
	var names []string

	for _, member := range distributed(container) {
		names = append(names, positionNames(member)...)

		for _, declared := range analyzer.knownFields(member) {
			names = append(names, declared.name)
		}
	}

	return names
}

func positionNames(current *shape) []string {
	if current.kind != shapeTuple {
		return nil
	}

	names := make([]string, settings.EmptyLength, len(current.members))
	for position := range current.members {
		names = append(names, strconv.Itoa(position))
	}

	return names
}

// knownFields are the fields of a type, also when it can have more of them.
func (analyzer *Analyzer) knownFields(current *shape) []*field {
	if fields, known := analyzer.objectFields(current); known {
		return fields
	}

	return current.fields
}

// isLiteralKey reports whether the key of an element access is written out.
func isLiteralKey(key *shimast.Node) bool {
	return key.Kind == shimast.KindStringLiteral || key.Kind == shimast.KindNumericLiteral ||
		key.Kind == shimast.KindNoSubstitutionTemplateLiteral
}

// writtenType is the type that the declarations of a field say, or nil when that
// is not the type it has in the object.
func (prover *prover) writtenType(name *shimast.Node, symbol *shimast.Symbol) *shape {
	if symbol == nil {
		return anythingShape()
	}

	if isMappedField(name, symbol) {
		return nil
	}

	typed := slices.DeleteFunc(slices.Clone(symbol.Declarations()), func(declaration *shimast.Node) bool {
		return !declaresField(declaration) || declaration.Type() == nil
	})
	if slices.ContainsFunc(typed, func(declaration *shimast.Node) bool {
		return prover.dependsOnObject(name, declaration)
	}) {
		return nil
	}

	// A field of an intersection has the types of all its declarations.
	var declared []*shape
	for _, declaration := range typed {
		declared = prover.analyzer.appendAlike(declared, prover.analyzer.shapeOf(declaration.Type()))
	}

	if len(declared) == settings.EmptyLength {
		return anythingShape()
	}

	return prover.analyzer.intersectionOf(declared)
}

// isMappedField reports whether a member that is accessed is one of a mapped
// type, such as a Record: the compiler makes a symbol for it that belongs to no
// declaration. A field that several types of a union have is made the same way.
func isMappedField(name *shimast.Node, symbol *shimast.Symbol) bool {
	return isMemberAccess(name.Parent) && symbol.Flags()&shimast.SymbolFlagsTransient != noFlags &&
		shimast.SymbolParentOf(symbol) == nil
}

// dependsOnObject reports whether the type of a member is known only from the
// type of the object it belongs to. Inside of its own class, a type parameter
// stands for itself. What a package declares is not resolved at all.
func (prover *prover) dependsOnObject(name, declaration *shimast.Node) bool {
	return isMemberAccess(name.Parent) &&
		skipOuter(name.Parent.Expression()).Kind != shimast.KindThisKeyword &&
		prover.analyzer.projectFiles.has(sourceFileOf(declaration)) &&
		prover.analyzer.isOpen(declaration.Type())
}

func isMemberAccess(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression || node.Kind == shimast.KindElementAccessExpression
}

// methodScopes are what the type parameters around a method stand for at a call
// of it, one for each type that the object can have. There is none when the type
// of the object does not tell.
func (prover *prover) methodScopes(call, callee *shimast.Node) []*typeScope {
	accessed := skipOuter(call.Expression())
	if accessed.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	method := prover.memberOf(prover.objectType(accessed.Expression()), accessed.Name().Text())
	if method == nil {
		return nil
	}

	var scopes []*typeScope

	var visit func(part *shape)

	visit = func(part *shape) {
		if part.kind == shapeFunction && part.signature == callee {
			scopes = append(scopes, part.scope)
		}

		// The members are the types of a union or an intersection, or overloads.
		for _, member := range part.members {
			visit(member)
		}
	}
	visit(method)

	return scopes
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

		found, known := prover.analyzer.valueUnder(member, name)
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
// or nil when the plugin does not follow where the object comes from. While it is
// worked out it is nil too, so that a const that is made of itself ends.
func (prover *prover) objectType(expression *shimast.Node) *shape {
	if known, found := prover.objectTypes[expression]; found {
		return known
	}

	prover.objectTypes[expression] = nil
	prover.objectTypes[expression] = prover.typeOfObject(expression)

	return prover.objectTypes[expression]
}

func (prover *prover) typeOfObject(expression *shimast.Node) *shape {
	if assertion := outerAssertion(expression); assertion != nil {
		return prover.analyzer.shapeOf(assertedType(assertion))
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindNewExpression:
		return prover.instanceType(expression)
	case shimast.KindCallExpression:
		return prover.returnedType(expression)
	case shimast.KindSuperKeyword:
		return prover.extendedType(expression)
	case shimast.KindAwaitExpression:
		return prover.awaitedType(skipOuter(expression.Expression()))
	default:
		return prover.readType(expression)
	}
}

// extendedType is the type that the class around super extends.
func (prover *prover) extendedType(expression *shimast.Node) *shape {
	extended := extendedNode(expression)
	if extended == nil {
		return nil
	}

	return prover.analyzer.shapeOf(extended)
}

// extendedNode is the type in the extends clause of the class around super.
func extendedNode(expression *shimast.Node) *shimast.Node {
	for outer := expression.Parent; outer != nil; outer = outer.Parent {
		if !isClassLike(outer) {
			continue
		}

		if extended := extendedBy(outer); len(extended) > settings.EmptyLength {
			return extended[settings.FirstElement]
		}

		return nil
	}

	return nil
}

// readType is the type of an object that is read from where it stands already.
func (prover *prover) readType(expression *shimast.Node) *shape {
	switch expression.Kind {
	case shimast.KindIdentifier:
		return prover.variableType(prover.symbolOf(expression))
	case shimast.KindPropertyAccessExpression:
		return prover.fieldType(expression.Name())
	case shimast.KindElementAccessExpression:
		return prover.elementType(expression)
	case shimast.KindConditionalExpression:
		either := expression.AsConditionalExpression()

		return prover.eitherType(either.WhenTrue, either.WhenFalse)
	case shimast.KindBinaryExpression:
		return prover.fallbackType(expression.AsBinaryExpression())
	default:
		return nil
	}
}

// eitherType is the type of one of two expressions.
func (prover *prover) eitherType(first, second *shimast.Node) *shape {
	firstType, secondType := prover.objectType(first), prover.objectType(second)
	if firstType == nil || secondType == nil {
		return nil
	}

	return prover.analyzer.unionOf([]*shape{firstType, secondType})
}

// fallbackType is the type of first ?? second and of first || second.
func (prover *prover) fallbackType(operation *shimast.BinaryExpression) *shape {
	switch operation.OperatorToken.Kind {
	case shimast.KindQuestionQuestionToken, shimast.KindBarBarToken:
		return prover.eitherType(operation.Left, operation.Right)
	default:
		return nil
	}
}

// elementType is the type of boxes[index] or holder["box"].
func (prover *prover) elementType(access *shimast.Node) *shape {
	key := access.AsElementAccessExpression().ArgumentExpression
	if isLiteralKey(key) {
		return prover.memberOrElement(prover.objectType(access.Expression()), key.Text())
	}

	return prover.elementOf(prover.objectType(access.Expression()))
}

func (prover *prover) memberOrElement(container *shape, name string) *shape {
	if declared := prover.memberOf(container, name); declared != nil {
		return declared
	}

	return prover.elementOf(container)
}

// elementOf is the type of every element of an array, a tuple or a Set, and of
// every entry of a Map, or nil for any other type.
func (prover *prover) elementOf(container *shape) *shape {
	if container == nil {
		return nil
	}

	switch container.kind {
	case shapeArray, shapeSet:
		return container.element()
	case shapeTuple:
		return prover.analyzer.unionOf(container.members)
	case shapeMap:
		return newShape(shapeTuple, container.name, container.members...)
	default:
		return nil
	}
}

// variableType is the declared type of a variable, or the type of what it is
// made of.
func (prover *prover) variableType(symbol *shimast.Symbol) *shape {
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	return prover.boundType(symbol.Declarations()[settings.FirstElement])
}

// boundType is the type of what a variable, a parameter or an element of a
// pattern is bound to. Without an annotation only a const is followed: anything
// else can get another value of the same TypeScript type.
func (prover *prover) boundType(declaration *shimast.Node) *shape {
	switch {
	case declaration.Kind == shimast.KindBindingElement:
		return prover.takenType(declaration)
	case declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindParameter:
		return nil
	case declaration.Type() != nil:
		return prover.analyzer.shapeOf(declaration.Type())
	case declaration.Kind == shimast.KindParameter || !isConstantDeclaration(declaration):
		return nil
	case declaration.Initializer() != nil:
		return prover.objectType(declaration.Initializer())
	}

	if loop := declaration.Parent.Parent; loop.Kind == shimast.KindForOfStatement {
		return prover.elementOf(prover.objectType(loop.Expression()))
	}

	return nil
}

// takenType is the type of what an element of a pattern takes out of the value
// that the pattern takes apart.
func (prover *prover) takenType(element *shimast.Node) *shape {
	pattern := element.Parent

	container := prover.boundType(pattern.Parent)
	if container == nil {
		return nil
	}

	index := slices.Index(pattern.Elements(), element)

	taken, known := prover.analyzer.patternPart(pattern, index, prover.analyzer.withoutMembers(container, isNullish))
	if !known {
		return nil
	}

	if element.Initializer() == nil {
		return taken
	}

	fallback := prover.objectType(element.Initializer())
	if fallback == nil {
		return nil
	}

	return prover.analyzer.unionOf([]*shape{taken, fallback})
}

// instanceType is the type of what new Box<Item>() makes.
func (prover *prover) instanceType(call *shimast.Node) *shape {
	symbol := prover.symbolOf(skipOuter(call.Expression()))
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	class := symbol.Declarations()[settings.FirstElement]

	switch {
	case !isClassLike(class):
		return nil
	case len(class.TypeParameters()) == settings.EmptyLength:
		return prover.analyzer.whole(func() *shape { return prover.analyzer.declaredShape(symbol, class) })
	case !prover.tellsTypeArguments(call):
		return nil
	default:
		return prover.analyzer.whole(func() *shape { return prover.analyzer.usedShape(call, symbol, class) })
	}
}

// tellsTypeArguments reports whether what a call makes has no condition that
// its type arguments do not say. TypeScript infers those that are not written
// from the arguments, and number from a PositiveNumber, but an object that is
// passed can be what the call returns.
func (prover *prover) tellsTypeArguments(call *shimast.Node) bool {
	return len(call.TypeArguments()) > settings.EmptyLength ||
		!slices.ContainsFunc(call.Arguments(), prover.mayPassConditions)
}

// mayPassConditions reports whether an argument can be an object with
// conditions.
func (prover *prover) mayPassConditions(argument *shimast.Node) bool {
	if !mayBeObject(prover.analyzer.checker.GetTypeAtLocation(argument)) {
		return false
	}

	declared := prover.objectType(argument)

	return declared == nil || prover.analyzer.mayHaveConditions(declared, map[*shape]bool{})
}

func mayBeObject(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(current.Types(), mayBeObject)
	}

	return current.Flags()&primitiveFlags == noFlags
}

// returnedType is the declared type of what a call returns.
func (prover *prover) returnedType(call *shimast.Node) *shape {
	if taken := prover.takenByMethod(call); taken != nil {
		return taken
	}

	returned := prover.returnAnnotation(call)
	if returned == nil {
		return nil
	}

	return prover.typeAtCall(call, returned.Parent, returned)
}

// awaitedType is the declared type of what the Promise of a call resolves to.
func (prover *prover) awaitedType(call *shimast.Node) *shape {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	returned := prover.returnAnnotation(call)
	if promised := prover.analyzer.promisedType(returned); promised != nil {
		return prover.typeAtCall(call, returned.Parent, promised)
	}

	return nil
}

// returnAnnotation is the return type that the callee of a call declares, or nil.
func (prover *prover) returnAnnotation(call *shimast.Node) *shimast.Node {
	signature := prover.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return nil
	}

	return signature.Declaration().Type()
}

// typeAtCall is an annotation of a callee at a call of it, or nil when it
// depends on a type parameter that nothing written says.
func (prover *prover) typeAtCall(call, callee, annotation *shimast.Node) *shape {
	if !prover.analyzer.isOpen(annotation) {
		return prover.analyzer.shapeOf(annotation)
	}

	scopes, known := prover.callScopes(call, callee)
	if !known || len(callee.TypeParameters()) > settings.EmptyLength && !prover.tellsTypeArguments(call) {
		return nil
	}

	return prover.analyzer.unionOf(prover.analyzer.shapesWithin(scopes, annotation))
}

// takenByMethod is the type of what a method takes out of an array, a Set or a
// Map, or nil for any other call.
func (prover *prover) takenByMethod(call *shimast.Node) *shape {
	accessed := skipOuter(call.Expression())
	if accessed.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	container := prover.objectType(accessed.Expression())
	if container == nil {
		return nil
	}

	method := accessed.Name().Text()

	switch container.kind {
	case shapeMap:
		return takenFromMap(container, method)
	case shapeSet:
		if method == valuesMethod {
			return container
		}
	case shapeArray:
		return takenFromArray(container, method)
	default:
	}

	return nil
}

func takenFromMap(container *shape, method string) *shape {
	switch method {
	case "get":
		return container.members[valueMember]
	case valuesMethod:
		return arrayShape(container.members[valueMember])
	case "keys":
		return arrayShape(container.members[keyMember])
	case "entries":
		return container
	default:
		return nil
	}
}

func takenFromArray(container *shape, method string) *shape {
	switch {
	case slices.Contains(takingMethods(), method):
		return container.element()
	case slices.Contains(partMethods(), method):
		return arrayShape(container.element())
	default:
		return nil
	}
}

// The methods of an array, a Set, a Map or a text that several parts of the plugin
// name.
const (
	popMethod     = "pop"
	reverseMethod = "reverse"
	shiftMethod   = "shift"
	sliceMethod   = "slice"
	valuesMethod  = "values"
)

// takingMethods are the methods of an array that return one of its elements.
func takingMethods() []string { return []string{"at", findMethod, "findLast", popMethod, shiftMethod} }

// partMethods are the methods of an array that return an array, or an iterator,
// of its elements.
func partMethods() []string {
	return []string{
		filterMethod, reverseMethod, sliceMethod, sortMethod, spliceMethod, "toReversed", toSortedMethod, valuesMethod,
	}
}
