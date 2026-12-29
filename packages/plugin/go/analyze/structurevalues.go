package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueSearch proves that no value which an expression can have has a cycle over some
// fields. Every object that the program makes points only to objects that were there
// before it, because nothing writes these fields later (unchangedNames). So an object
// has no cycle when none of the objects that it is made of has one. The search follows
// these objects back to where they are made. It takes a variable or a function that it
// meets again as proven: the value that it had before was older.
type valueSearch struct {
	found *structures
	seen  map[*shimast.Node]bool
	// failed is the first place whose value is not known to have no cycle.
	failed *obstacle
	// start is the expression whose value a walk goes through.
	start *shimast.Node
	names []string
	// asked are the parameters whose callers have to give a value without a cycle.
	asked []*shimast.Node
	// isCounted says that the walk is a loop, whose rounds the emitted code counts.
	isCounted bool
}

// The reasons why a value is not known to have no cycle.
const (
	unknownValueMade  = "gives a value that is not proven to have no cycle"
	unfinishedObject  = "gives an object whose construction may not have ended"
	runsReviver       = "changes the parsed value with a function, which can close a cycle"
	changedAfterUse   = "changes a list that already is a part of an object"
	readsAccessor     = "gives an object whose part has code of its own, which can give a new value at every read"
	unknownListValues = "gives elements that are not proven to have no cycle"
)

// cycleIn is the first place that can give a value of an expression a cycle over some
// fields, or nil when it has none.
func (found *structures) cycleIn(expression *shimast.Node, names []string, isCounted bool) *obstacle {
	question := cycleQuestion{expression: expression, names: keyOf(names), isCounted: isCounted}
	if known, isKnown := found.cycles[question]; isKnown {
		return known
	}

	search := found.searchCycle(expression, names, isCounted)
	for len(search.names) > len(names) && search.failed == nil {
		names = search.names
		search = found.searchCycle(expression, names, isCounted)
	}

	for _, parameter := range search.asked {
		found.ask(parameter, search.names, isCounted)
	}

	found.cycles[question] = search.failed

	return search.failed
}

// searchCycle is one search of cycleIn. It ends with more names than it began with when it meets
// a value from a further field: the values that it had passed before have to be asked for the new
// name too, by the next search. So there are never more searches than names.
func (found *structures) searchCycle(expression *shimast.Node, names []string, isCounted bool) *valueSearch {
	search := &valueSearch{
		found: found, names: names, seen: map[*shimast.Node]bool{}, failed: nil, start: skipOuter(expression),
		isCounted: isCounted, asked: nil,
	}
	search.value(expression)

	return search
}

// cycleQuestion is an expression and the fields over which it may have no cycle.
type cycleQuestion struct {
	expression *shimast.Node
	names      string
	isCounted  bool
}

func (search *valueSearch) fail(node *shimast.Node, reason string) {
	if search.failed == nil {
		search.failed = &obstacle{node: node, reason: reason}
	}
}

// value follows an expression.
func (search *valueSearch) value(expression *shimast.Node) {
	expression = skipOuter(expression)
	if search.failed != nil || search.seen[expression] {
		return
	}

	search.seen[expression] = true

	if !search.found.analyzer.isPrimitive(expression) || !search.found.analyzer.trustOf(expression).checked {
		search.held(expression)
	}
}

// held follows an expression that can give an object.
func (search *valueSearch) held(expression *shimast.Node) {
	switch expression.Kind {
	case shimast.KindIdentifier:
		search.name(expression)
	case shimast.KindObjectLiteralExpression:
		search.object(expression)
	case shimast.KindArrayLiteralExpression:
		for _, element := range expression.Elements() {
			search.element(element)
		}
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		search.member(expression)
	case shimast.KindCallExpression:
		search.call(expression)
	case shimast.KindNewExpression:
		search.construction(expression)
	default:
		search.operation(expression)
	}
}

// operation follows the operators that give one of their operands, and knows those that
// give no object.
func (search *valueSearch) operation(expression *shimast.Node) {
	switch expression.Kind {
	case shimast.KindConditionalExpression:
		search.value(expression.AsConditionalExpression().WhenTrue)
		search.value(expression.AsConditionalExpression().WhenFalse)
	case shimast.KindBinaryExpression:
		search.operator(expression)
	case shimast.KindTemplateExpression, shimast.KindTypeOfExpression, shimast.KindVoidExpression,
		shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindOmittedExpression,
		shimast.KindArrowFunction, shimast.KindFunctionExpression:
		// A function has none of the fields: a write would give it one.
	case shimast.KindThisKeyword:
		search.fail(expression, unfinishedObject)
	default:
		if !isPrimitiveLiteral(expression) {
			search.fail(expression, unknownValueMade)
		}
	}
}

func (search *valueSearch) operator(expression *shimast.Node) {
	operation := expression.AsBinaryExpression()

	switch operation.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken, shimast.KindAmpersandAmpersandToken:
		search.value(operation.Left)
		search.value(operation.Right)
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		search.value(operation.Right)
	default:
		if isAssignmentOperator(operation.OperatorToken.Kind) && !search.found.analyzer.isPrimitive(expression) {
			search.fail(expression, unknownValueMade)
		}
	}
}

// element follows an element of a list, or the elements of another list.
func (search *valueSearch) element(element *shimast.Node) {
	if !isSpread(element) {
		search.value(element)

		return
	}

	if !search.found.isPlainArray(element.Expression()) {
		search.fail(element, unknownListValues)

		return
	}

	search.value(element.Expression())
}

// object follows the fields of a literal that belong to the walk.
func (search *valueSearch) object(literal *shimast.Node) {
	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if property.Kind == shimast.KindSpreadAssignment {
			search.value(property.Expression())
		} else if name, isKnown := propertyName(property); !isKnown || slices.Contains(search.names, name) {
			search.property(property)
		}
	}
}

// property follows the value of a field of a literal.
func (search *valueSearch) property(property *shimast.Node) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		search.value(property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		search.name(property.Name())
	case shimast.KindGetAccessor, shimast.KindSetAccessor:
		search.fail(property, readsAccessor)
	default:
		// A method has none of the fields.
	}
}

// propertyName is the name of a member of a literal or a class.
func propertyName(property *shimast.Node) (string, bool) {
	name := property.Name()
	if name == nil || name.Kind == shimast.KindComputedPropertyName {
		return "", false
	}

	return nameText(name), true
}

// member follows a field or an element of a value. The value itself has no cycle over the
// fields and the one that is read.
func (search *valueSearch) member(access *shimast.Node) {
	analyzer := search.found.analyzer

	if analyzer.readsElement(access) {
		search.elementsOf(access.Expression())

		return
	}

	name, isKnown := analyzer.accessedName(access)
	if !isKnown || !search.found.isPart(search.found.memberSymbol(access, name), name) {
		search.fail(access, unknownValueMade)

		return
	}

	search.field(access, access.Expression(), name)
}

// field follows a field of an object. A field that does not belong to the walk leads
// from an object that nobody has walked, so the object has to have no cycle over it too.
func (search *valueSearch) field(place, object *shimast.Node, name string) {
	if place == search.start {
		search.start = skipOuter(object)
	}

	if slices.Contains(search.names, name) {
		search.value(object)

		return
	}

	names := withNames(search.names, name)
	if changed := search.found.unchangedNames(names); changed != nil {
		search.fail(place, "gives a value from a field that can change: "+search.found.describe(changed))

		return
	}

	if len(names) > settings.StructureNameLimit {
		search.fail(place, unknownValueMade)

		return
	}

	search.names = names
	search.value(object)
}

// call follows what a function gives back.
func (search *valueSearch) call(call *shimast.Node) {
	runs := search.found.edges.runsAt(call)

	switch {
	case search.found.readsText(call):
	case search.fromList(call):
	case len(runs) == settings.EmptyLength || slices.ContainsFunc(runs, func(run codeRun) bool { return !run.direct }):
		search.fail(call, reasonOfResult(call))
	default:
		for _, run := range runs {
			search.results(run.code)
		}
	}
}

// reasonOfResult says why the result of a call is not known.
func reasonOfResult(call *shimast.Node) string {
	callee := skipOuter(call.Expression())
	if accessedNameIs(callee, "parse") && len(call.Arguments()) > singleArgument {
		return runsReviver
	}

	return unknownValueMade
}

// readsText reports whether a call is JSON.parse(text): what it makes is a tree. With a
// second argument a function gets every object of the result as this and can change it
// (https://tc39.es/ecma262/multipage/structured-data.html#sec-internalizejsonproperty).
func (found *structures) readsText(call *shimast.Node) bool {
	return len(call.Arguments()) == singleArgument && !isSpread(call.Arguments()[settings.FirstArgument]) &&
		found.isParsing(call)
}

// isParsing reports whether a call is one of JSON.parse.
func (found *structures) isParsing(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if !accessedNameIs(callee, "parse") {
		return false
	}

	object := skipOuter(callee.Expression())

	return object.Kind == shimast.KindIdentifier && object.Text() == jsonObject &&
		found.analyzer.isGlobalLibrary(object) && !found.analyzer.givesGlobal(jsonObject)
}

// fromList follows a method of an array that gives elements of it, or a new list. It
// reports whether the call is one.
func (search *valueSearch) fromList(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || !search.found.isPlainArray(callee.Expression()) {
		return false
	}

	list, name := callee.Expression(), callee.Name().Text()

	switch {
	case slices.Contains(slices.Concat(listsOfParts(), partsOfLists()), name):
		search.value(list)
	case name == concatMethod:
		search.value(list)

		for _, argument := range call.Arguments() {
			search.element(argument)
		}
	case name == mapMethod || name == flatMapMethod:
		search.mapped(call)
	default:
		return false
	}

	return true
}

// mapped follows what the callback of a method gives back.
func (search *valueSearch) mapped(call *shimast.Node) {
	given := search.found.callbackCall(call)
	if given == nil {
		search.fail(call, unknownListValues)

		return
	}

	callback := skipOuter(given.callback)
	if callback.Kind == shimast.KindIdentifier {
		callback = search.found.analyzer.functionOfSymbol(search.found.analyzer.valueSymbol(callback))
	}

	if callback == nil {
		search.fail(call, unknownListValues)

		return
	}

	search.results(callback)
}

// results follows every value that a function gives back.
func (search *valueSearch) results(function *shimast.Node) {
	if search.seen[function] {
		return
	}

	search.seen[function] = true

	if !isCode(function) || isClass(function) || leavesStack(function) {
		search.fail(function, unknownValueMade)

		return
	}

	if function.Body().Kind != shimast.KindBlock {
		search.value(function.Body())

		return
	}

	for _, given := range returnedBy(function) {
		search.value(given)
	}
}

// returnedBy are the values that the return statements of a function give.
func returnedBy(function *shimast.Node) []*shimast.Node {
	var values []*shimast.Node

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if shimast.IsFunctionLike(node) || isClass(node) {
			return false
		}

		if node.Kind == shimast.KindReturnStatement && node.Expression() != nil {
			values = append(values, node.Expression())
		}

		node.ForEachChild(visit)

		return false
	}
	function.Body().ForEachChild(visit)

	return values
}

// construction follows the fields that a class gives its objects. Nothing may know the
// object before its construction ends: a value that has this in it is none that the search
// knows, so a cycle over this is found where the value is made.
func (search *valueSearch) construction(call *shimast.Node) {
	runs := search.found.edges.runsAt(call)
	index := slices.IndexFunc(runs, func(run codeRun) bool { return isClass(run.code) })

	class := search.found.classOf(call)
	if class == nil || index >= settings.FirstElement && runs[index].code != class || hasDecorator(class) ||
		extendedBy(class) != nil {
		search.fail(call, unknownValueMade)

		return
	}

	if search.seen[class] {
		return
	}

	search.seen[class] = true

	for _, member := range class.Members() {
		search.classMember(call, member)
	}
}

// classOf is the class whose objects a new expression makes, or nil.
func (found *structures) classOf(call *shimast.Node) *shimast.Node {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := found.analyzer.valueSymbol(callee)
	if symbol == nil || symbol.ValueDeclaration() == nil || !isClass(symbol.ValueDeclaration()) ||
		found.getsOtherValues(symbol) {
		return nil
	}

	return symbol.ValueDeclaration()
}

// classMember follows what a member of a class gives the fields of an object.
func (search *valueSearch) classMember(call, member *shimast.Node) {
	if member.Kind == shimast.KindConstructor && member.Body() != nil {
		search.constructor(member)

		return
	}

	if name, isKnown := propertyName(member); isKnown && !slices.Contains(search.names, name) {
		return
	}

	switch member.Kind {
	case shimast.KindPropertyDeclaration:
		search.initialized(member)
	case shimast.KindGetAccessor, shimast.KindSetAccessor:
		search.fail(call, readsAccessor)
	default:
	}
}

// initialized follows the first value of a field of a class.
func (search *valueSearch) initialized(field *shimast.Node) {
	if !isStaticMember(field) && field.Initializer() != nil {
		search.value(field.Initializer())
	}
}

// constructor follows the fields that a constructor writes.
func (search *valueSearch) constructor(constructor *shimast.Node) {
	if len(returnedBy(constructor)) > settings.EmptyLength {
		search.fail(constructor, unknownValueMade)

		return
	}

	for _, parameter := range constructor.Parameters() {
		if parameter.ModifierFlags() != noFlags && slices.Contains(search.names, parameter.Name().Text()) {
			search.name(parameter.Name())
		}
	}

	for _, name := range search.names {
		search.writtenIn(constructor, name)
	}
}

// writtenIn follows the values that a constructor writes into a field.
func (search *valueSearch) writtenIn(constructor *shimast.Node, name string) {
	for _, access := range search.found.partsIndex().reads[name] {
		if outerFunction(access) == constructor {
			search.written(access)
		}
	}
}

// written follows the value that a constructor writes into a field.
func (search *valueSearch) written(access *shimast.Node) {
	if access.Kind != shimast.KindBindingElement && isWriteTarget(access) && search.found.buildsObject(access) {
		search.value(assignedValue(access))
	}
}
