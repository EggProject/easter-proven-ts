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

// value follows an expression. What a module exports stands for itself behind the namespace of the module
// too, as in shop.root.
func (search *valueSearch) value(expression *shimast.Node) {
	expression = search.found.exportedName(expression)
	if search.failed != nil || search.seen[expression] {
		return
	}

	search.seen[expression] = true

	if isDeclaration(expression) {
		search.declared(expression.Name(), expression)

		return
	}

	if !search.found.analyzer.isPrimitive(expression) || !search.found.analyzer.trustOf(expression).checked {
		search.held(expression)
	}
}

// exportedName is the name of what a module exports in an expression such as shop.Item, or the
// expression itself. Another file can write a member of the module, which is an object as CommonJS, and the
// declaration does not show this value: then the expression stays what it is, a field that changes.
func (found *structures) exportedName(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)

	exported := found.analyzer.behindModules(expression)

	name := exported.name
	if name != expression && found.unchangedFor([]string{nameText(name)}, atNoTime) != nil {
		return expression
	}

	// A new object in the place of a module has other members.
	if len(exported.between) > settings.EmptyLength && found.unchangedFor(exported.between, atAnyTime) != nil {
		return expression
	}

	return name
}

// held follows an expression that can give an object.
func (search *valueSearch) held(expression *shimast.Node) {
	if handed := search.found.handedIn(expression); handed != nil {
		search.from(expression, handed)

		return
	}

	switch expression.Kind {
	case shimast.KindIdentifier:
		search.name(expression)
	case shimast.KindObjectLiteralExpression:
		search.object(expression)
	case shimast.KindCallExpression:
		search.call(expression)
	case shimast.KindNewExpression:
		search.construction(expression)
	case shimast.KindAwaitExpression:
		search.awaited(expression.Expression())
	default:
		search.operation(expression)
	}
}

// awaited follows the value for which a Promise stands: what the return statements of an asynchronous
// function give. An object without a method then stands for itself
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-resolve-functions).
func (search *valueSearch) awaited(operand *shimast.Node) {
	operand = skipOuter(operand)
	if !search.found.analyzer.mayBeThenable(operand) {
		search.value(operand)

		return
	}

	runs := search.found.edges.runsAt(operand)
	if operand.Kind != shimast.KindCallExpression || !areKnown(runs) {
		search.fail(operand, unknownValueMade)

		return
	}

	for _, run := range runs {
		search.promised(run.code)
	}
}

// promised follows every value that a function gives back, or for which a Promise that it gives
// back stands.
func (search *valueSearch) promised(function *shimast.Node) {
	if search.seen[function] {
		return
	}

	search.seen[function] = true

	if !isCode(function) || isClass(function) || makesGenerator(function) || function.Body() == nil {
		search.fail(function, unknownValueMade)

		return
	}

	for _, given := range resultsIn(function) {
		search.awaited(given)
	}
}

// areKnown reports whether calls run only functions that the program shows.
func areKnown(runs []graphRun) bool {
	return len(runs) > settings.EmptyLength &&
		!slices.ContainsFunc(runs, func(run graphRun) bool { return !run.direct })
}

// from follows every value that a place hands on.
func (search *valueSearch) from(place *shimast.Node, handed *handedParts) {
	if handed == nil {
		search.fail(place, unknownValueMade)

		return
	}

	if handed.unknown != nil {
		search.fail(handed.unknown, unknownListValues)

		return
	}

	for _, part := range handed.all {
		switch part.kind {
		case handsValue, handsElements:
			search.value(part.value)
		case handsField:
			search.field(place, part.value, part.name)
		case handsResults, handsSpreadResults:
			search.results(part.value)
		default:
		}
	}
}

// operation knows the expressions that give no object.
func (search *valueSearch) operation(expression *shimast.Node) {
	switch expression.Kind {
	case shimast.KindTemplateExpression, shimast.KindTypeOfExpression, shimast.KindVoidExpression,
		shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression,
		shimast.KindArrowFunction, shimast.KindFunctionExpression:
		// A function has none of the fields: a write would give it one.
	case shimast.KindThisKeyword:
		search.fail(expression, unfinishedObject)
	default:
		if !isPrimitiveLiteral(expression) && !search.calculates(expression) {
			search.fail(expression, unknownValueMade)
		}
	}
}

// calculates reports whether an expression has an operator that makes a new value without parts.
func (search *valueSearch) calculates(expression *shimast.Node) bool {
	return expression.Kind == shimast.KindBinaryExpression &&
		(!isAssignmentOperator(expression.AsBinaryExpression().OperatorToken.Kind) ||
			search.found.analyzer.isPrimitive(expression))
}

// object follows the fields of a literal that belong to the walk.
func (search *valueSearch) object(literal *shimast.Node) {
	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if property.Kind == shimast.KindSpreadAssignment {
			search.value(property.Expression())
		} else if name, isKnown := propertyName(property); !isKnown || isWalked(search.names, name) {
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

// field follows a field of an object. A field that does not belong to the walk leads
// from an object that nobody has walked, so the object has to have no cycle over it too.
func (search *valueSearch) field(place, object *shimast.Node, name string) {
	if place == search.start {
		search.start = skipOuter(object)
	}

	if isWalked(search.names, name) {
		search.value(object)

		return
	}

	names := withNames(search.names, name)
	if changed := search.found.unchangedFor(names, atNoTime); changed != nil {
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
	case !areKnown(runs):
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

// results follows every value that a function gives back.
func (search *valueSearch) results(function *shimast.Node) {
	if search.seen[function] {
		return
	}

	search.seen[function] = true

	if !search.found.givesResultsAtOnce(function) {
		search.fail(function, unknownValueMade)

		return
	}

	for _, given := range resultsIn(function) {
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
	class := search.found.endingClassNamed(call.Expression())
	if class == nil {
		search.fail(call, unknownValueMade)

		return
	}

	classes, isKnown := search.found.chainOf(class)

	if !isKnown || slices.ContainsFunc(search.found.edges.runsAt(call), func(run graphRun) bool {
		return isClass(run.code) && !slices.Contains(classes, run.code)
	}) {
		search.fail(call, unknownValueMade)

		return
	}

	for _, part := range classes {
		search.classMembers(call, part)
	}
}

func (search *valueSearch) classMembers(call, class *shimast.Node) {
	if search.seen[class] {
		return
	}

	search.seen[class] = true

	for _, member := range class.Members() {
		search.classMember(call, member)
	}
}

// chainOf is a class behind the classes that it extends, all of them classes of the program. It is
// false when a constructor can give an object that was already there: one of another library, one
// that a decorator puts in its place, or one that returns an object
// (https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Classes/constructor).
func (found *structures) chainOf(class *shimast.Node) ([]*shimast.Node, bool) {
	chain := []*shimast.Node{class}

	for extendedBy(class) != nil {
		class = found.endingClassNamed(extendedBy(class))
		if class == nil || slices.Contains(chain, class) {
			return nil, false
		}

		chain = append(chain, class)
	}

	slices.Reverse(chain)

	return chain, !slices.ContainsFunc(chain, givesOtherObject)
}

// givesOtherObject reports whether a constructor returns something, or a decorator can replace it.
func givesOtherObject(class *shimast.Node) bool {
	constructor := constructorOf(class)

	return hasDecorator(class) || constructor != nil && len(returnedBy(constructor)) > settings.EmptyLength
}

// makesNewObjects reports whether every object that the constructor of a class gets is new.
func (found *structures) makesNewObjects(class *shimast.Node) bool {
	_, isKnown := found.chainOf(class)

	return isKnown
}

// endingClassNamed is the class that an expression names, also behind the namespace of a module as in
// new shop.Item(), or is, or nil.
func (found *structures) endingClassNamed(name *shimast.Node) *shimast.Node {
	name = found.exportedName(name)
	if name.Kind != shimast.KindIdentifier {
		return classIn(name)
	}

	symbol := found.analyzer.valueSymbol(name)
	if !isDeclaredOnce(symbol) || found.getsOtherValues(symbol) {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil {
		return classIn(skipOuter(declaration.Initializer()))
	}

	return classIn(declaration)
}

// classIn is a node that is a class, or nil.
func classIn(node *shimast.Node) *shimast.Node {
	if !isClass(node) {
		return nil
	}

	return node
}

// classMember follows what a member of a class gives the fields of an object.
func (search *valueSearch) classMember(call, member *shimast.Node) {
	if member.Kind == shimast.KindConstructor && member.Body() != nil {
		search.constructor(member)

		return
	}

	if name, isKnown := propertyName(member); isKnown && !isWalked(search.names, name) {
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
		if parameter.ModifierFlags() != noFlags && isWalked(search.names, parameter.Name().Text()) {
			search.name(parameter.Name())
		}
	}

	for _, name := range search.found.partsIndex().namesRead(search.names) {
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
