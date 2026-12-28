package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// growth is what the code of a loop can make larger. The size of such a value is
// no limit for the loop, because the limit moves away with every element. Code
// that the search does not know can make everything larger, so a kind of syntax
// that is not named here counts as such code.
type growth struct {
	analyzer *Analyzer
	// loop is the loop whose code is searched.
	loop *shimast.Node
	// functions are the functions of the project that the loop calls, and hidden the
	// ones that run because a value has them (inHidden). isHidden says that the search
	// is there.
	functions map[*shimast.Node]bool
	hidden    map[*shimast.Node]bool
	// captured are the enlarged variables that hidden code names from outside: an
	// earlier call can have declared them.
	captured map[*shimast.Symbol]bool
	// places are the expressions that name an enlarged variable where its list gets an
	// element.
	places map[*shimast.Symbol][]*shimast.Node
	// enlarged are the variables whose value can get a further element.
	enlarged map[*shimast.Symbol]bool
	// fields are the fields of this whose list can get a further element, and that
	// never give it to anything else.
	fields map[*shimast.Symbol]bool
	// ownFields are the expressions that read these fields where the list gets an element.
	ownFields []*shimast.Node
	// shortened are the variables whose value can lose an element.
	shortened map[*shimast.Symbol]bool
	// inBounds are the variables whose elements are written only at an index
	// that the condition of a loop keeps below the length.
	inBounds map[*shimast.Symbol]bool
	// atNumber are the writes to elements of a variable at a number that the code names.
	// They make a list at most as long as this number says, but put an element back into
	// one that lost it (keepsEmptied).
	atNumber map[*shimast.Symbol][]*shimast.Node
	// written are the names of the fields that get another text, list or object.
	written map[string]bool
	// limits are the values that the emitted code checks in every round, because the
	// loop ends only when this code does not move them.
	limits map[*shimast.Node]limitGuard
	// initializers are the values of the fields of the classes that the loop makes
	// objects of.
	initializers []*shimast.Node
	// unnamed are the lists that get an element and that no variable names, such as
	// groups.get(key) of a Map that the function makes.
	unnamed []*shimast.Node
	// reached are the lists that get an element and that another object holds, such as
	// basket.prices or groups[key].
	reached  []*shimast.Node
	isHidden bool
	// elements says that an element gets another text, list or object.
	elements bool
	// replaced says that a variable, a Set or a Map can get larger, so that a
	// result calculated from it can too.
	replaced bool
	// unknown says that code runs that the search does not know.
	unknown bool
	// foreign says that code can run in the loop that the program does not show, such
	// as a setter of an object that another program gives.
	foreign bool
}

// growthIn searches the code of a loop.
func (analyzer *Analyzer) growthIn(loop *shimast.Node) *growth {
	if known, found := analyzer.growths[loop]; found {
		return known
	}

	found := &growth{
		analyzer:     analyzer,
		loop:         loop,
		functions:    map[*shimast.Node]bool{},
		hidden:       map[*shimast.Node]bool{},
		isHidden:     false,
		initializers: nil,
		captured:     map[*shimast.Symbol]bool{},
		places:       map[*shimast.Symbol][]*shimast.Node{},
		unnamed:      nil,
		reached:      nil,
		enlarged:     map[*shimast.Symbol]bool{},
		fields:       map[*shimast.Symbol]bool{},
		ownFields:    nil,
		shortened:    map[*shimast.Symbol]bool{},
		inBounds:     map[*shimast.Symbol]bool{},
		atNumber:     map[*shimast.Symbol][]*shimast.Node{},
		written:      map[string]bool{},
		elements:     false,
		replaced:     false,
		unknown:      false,
		foreign:      !analyzer.runsNoOtherCode(loop),
		limits:       map[*shimast.Node]limitGuard{},
	}

	if loop.Kind == shimast.KindCallExpression {
		found.inFunction(skipOuter(loop.Arguments()[settings.FirstArgument]))
	} else {
		found.search(loop)
	}

	for symbol := range found.inBounds {
		if found.unknown || found.shortened[symbol] || analyzer.isAssignedIn(symbol, loop) {
			found.enlarged[symbol] = true
			delete(found.places, symbol)
		}
	}

	analyzer.growths[loop] = found

	return found
}

// isNone reports whether nothing at all gets larger in the loop.
func (found *growth) isNone() bool {
	return !found.unknown && !found.replaced && !found.elements &&
		len(found.enlarged) == settings.EmptyLength && len(found.fields) == settings.EmptyLength &&
		len(found.unnamed) == settings.EmptyLength && len(found.reached) == settings.EmptyLength &&
		len(found.written) == settings.EmptyLength
}

// search looks at a node and what runs with it. A function that is written there
// runs only when it is called.
func (found *growth) search(node *shimast.Node) {
	if isTypeNode(node) || shimast.IsFunctionLike(node) {
		return
	}

	found.inNode(node)

	if assigned := assignedExpression(node); assigned != nil && assigned.Kind != shimast.KindVariableDeclarationList {
		forEachTarget(assigned, found.inTarget)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		found.search(part)

		return false
	})
}

// inFunction searches the code of a function that runs, once.
func (found *growth) inFunction(function *shimast.Node) {
	if !found.enters(function) {
		return
	}

	if !isPlainFunction(function) || function.Body() == nil {
		found.unknown = true

		return
	}

	found.inBody(function)
}

// inCalled is inFunction for a function that a call names. One that is async runs until
// its first await in the call. What stands behind it runs only when the loop waits, and
// an await in the loop itself is code that the search does not know, so to search all
// of the function is more than enough. A generator runs its code step by step later.
func (found *growth) inCalled(function *shimast.Node) {
	if function.ModifierFlags()&shimast.ModifierFlagsAsync == noFlags || makesGenerator(function) ||
		function.Body() == nil {
		found.inFunction(function)

		return
	}

	if !found.enters(function) {
		return
	}

	// What the function gives back or waits for is asked for then at once.
	for _, name := range settledMembers() {
		found.inAccessors(name, readAccess)
	}

	found.inBody(function)
}

// settledMembers are the fields that await and the end of an async function read at
// once from a value, before other code runs
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-promise-resolve-functions).
func settledMembers() []string {
	return []string{constructorMember, thenMethod}
}

// enters reports whether the code of a function or a class still has to be searched,
// and records that it was.
func (found *growth) enters(function *shimast.Node) bool {
	searched := found.functions
	if found.isHidden {
		searched = found.hidden
	}

	if searched[function] {
		return false
	}

	searched[function] = true

	return true
}

// runs reports whether a node stands in code outside of the loop that runs with it.
func (found *growth) runs(node *shimast.Node) bool {
	return found.isSearched(outerFunction(node)) || found.isInInitializer(node)
}

func (found *growth) isInInitializer(node *shimast.Node) bool {
	return slices.ContainsFunc(found.initializers, func(initializer *shimast.Node) bool {
		return isInside(node, initializer)
	})
}

// isSearched reports whether the loop runs a function outside of it.
func (found *growth) isSearched(function *shimast.Node) bool {
	return found.functions[function] || found.hidden[function]
}

// inBody searches the code of a function, with the patterns and the default values of its
// parameters.
func (found *growth) inBody(function *shimast.Node) {
	for _, pattern := range parameterPatterns(function) {
		found.inNode(pattern)
	}

	for _, code := range append(parameterCode(function), function.Body()) {
		if code != nil {
			found.search(code)
		}
	}
}

// inNode records what a node does without its parts.
func (found *growth) inNode(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression:
		found.inCall(node)
	case shimast.KindNewExpression:
		if !found.analyzer.makesPlainObject(node) {
			found.inConstruction(node)
		}
	case shimast.KindPropertyAccessExpression:
		found.inMember(node)
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		found.inMembers(node, node.Expression())
	case shimast.KindObjectBindingPattern:
		found.inMembers(node, node)
	case shimast.KindObjectLiteralExpression:
		found.inLiteral(node)
	default:
		found.unknown = found.unknown || found.runsUnseenCode(node)
	}
}

// inLiteral searches the getters that a pattern such as ({ price: last } = box) runs.
func (found *growth) inLiteral(literal *shimast.Node) {
	for _, name := range found.analyzer.namesReadBy(literal) {
		if name.symbol == nil || isDeclaredOutside(name.symbol) && !found.analyzer.isGlobalLibrary(name.node) {
			found.unknown = true
		} else {
			found.inAccessors(name.symbol.Name(), readAccess)
		}
	}
}

// runsUnseenCode reports whether a node, without its parts, runs code that the search
// does not know.
func (found *growth) runsUnseenCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindSuperKeyword:
		return !callsBaseClass(node.Parent)
	case shimast.KindAwaitExpression:
		return !found.waitsLater(node)
	case shimast.KindClassDeclaration, shimast.KindClassExpression, shimast.KindDecorator, shimast.KindImportKeyword,
		shimast.KindWithStatement:
		return true
	default:
		return runsUnknownCode(node) || found.analyzer.runsForeignIterator(node) || found.analyzer.runsConversion(node)
	}
}

// runsForeignIterator reports whether a node takes the elements of a value whose iterator
// is not known to be the one of the library.
func (analyzer *Analyzer) runsForeignIterator(node *shimast.Node) bool {
	if !analyzer.runsIterator(node) {
		return false
	}

	if node.Kind != shimast.KindSpreadElement && node.Kind != shimast.KindForOfStatement {
		return true
	}

	return !analyzer.stepsPlainly(node.Expression()) && !analyzer.givesListIterator(node.Expression())
}

// waitsLater reports whether an await stands in an async function that the loop calls,
// and not in the loop or the function around it: then the rounds go on without it. What
// the function waits for has to be a value of a known type of the project or a Promise.
func (found *growth) waitsLater(wait *shimast.Node) bool {
	function := outerFunction(wait)

	return found.isSearched(function) && !isInside(found.loop, function) &&
		!isInside(function, found.loop) && found.analyzer.isKnownValue(wait.Expression())
}

// saysNothing reports whether a type does not say what a value is.
func saysNothing(current *shimchecker.Type) bool {
	return current == nil || current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != noFlags
}

// isKnownValue reports whether a value is no object, or one whose type the project or
// the library declares.
func (analyzer *Analyzer) isKnownValue(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)
	if saysNothing(current) {
		return false
	}

	return isPrimitiveType(current) || current.Symbol() != nil &&
		!slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
			return sourceFileOf(declaration).IsDeclarationFile && !isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// inMember searches the getters and setters that reading or writing a field can
// run. An interface does not say whether the object has one, so every one of the
// program with this name counts. The code of a package is not known, and neither is
// what a field of the platform does when it is written. An object of another program
// can have an accessor that makes a list longer: the emitted code checks the limits of
// the loop for that (checksLimit).
func (found *growth) inMember(access *shimast.Node) {
	analyzer := found.analyzer
	object, name := access.Expression(), access.Name()

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		found.unknown = true

		return
	}

	switch {
	case analyzer.isPrimitive(object) || analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(object)):
	case !isDeclaredOutside(symbol):
		found.inHidden(analyzer.accessorsNamed(name.Text(), accessOf(access), object))
	case callOf(access) != nil:
	default:
		found.unknown = found.unknown || isWriteTarget(access) || !analyzer.isGlobalLibrary(name) ||
			len(analyzer.accessorsNamed(name.Text(), accessOf(access), object)) > settings.EmptyLength
	}
}

func (found *growth) inAccessors(name string, access memberAccess) {
	found.inHidden(found.analyzer.accessorsNamed(name, access, nil))
}

// inHidden searches functions that run because a value has them. An earlier call can
// have made this value: a variable that such code names from outside is then the one of
// the earlier call, and its list can be the one that is read now.
func (found *growth) inHidden(functions []*shimast.Node) {
	wasHidden := found.isHidden
	found.isHidden = true

	for _, function := range functions {
		found.inFunction(function)
	}

	found.isHidden = wasHidden
}

// inMembers does the same for the fields that a node reads or writes without naming
// one, such as box[name], { ...box } or a pattern.
func (found *growth) inMembers(node, object *shimast.Node) {
	accessors, isKnown := found.analyzer.accessorsOf(node, object)
	if !isKnown {
		found.unknown = true

		return
	}

	found.inHidden(accessors)

	current := found.analyzer.checker.GetTypeAtLocation(object)
	if !found.analyzer.isArrayLike(current) &&
		slices.ContainsFunc(found.analyzer.checker.GetPropertiesOfType(current), isDeclaredOutside) {
		found.unknown = true
	}
}

// isDeclaredOutside reports whether a member is one of the platform or of a package.
func isDeclaredOutside(member *shimast.Symbol) bool {
	return slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		return sourceFileOf(declaration).IsDeclarationFile
	})
}

// makesPlainObject reports whether new makes an object of the library without
// code of the project: an error, a date, or a list, a Set or a Map of a list.
func (analyzer *Analyzer) makesPlainObject(node *shimast.Node) bool {
	constructor := skipOuter(node.Expression())

	return constructor.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(constructor) &&
		slices.Contains([]string{
			arrayTypeName,
			dateObject,
			errorTypeName,
			mapTypeName,
			rangeErrorTypeName,
			setTypeName,
			"SyntaxError",
			typeErrorTypeName,
		}, constructor.Text()) &&
		!slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
			return !analyzer.isPrimitive(argument) &&
				!analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(argument))
		})
}

// inTarget records a variable, a field or an element that is assigned.
func (found *growth) inTarget(target *shimast.Node) {
	fixed := hasFixedSize(found.analyzer.checker.GetTypeAtLocation(target))

	switch target.Kind {
	case shimast.KindIdentifier:
		found.replaced = found.replaced || !fixed
	case shimast.KindPropertyAccessExpression:
		if name := target.Name().Text(); name == lengthProperty {
			found.changes(target.Expression())
		} else if !fixed {
			found.written[name] = true
		}
	case shimast.KindElementAccessExpression:
		found.elements = found.elements || !fixed
		found.inElement(target)
	default:
		found.unknown = true
	}
}

// hasFixedSize reports whether every value of a type has the same size: a number,
// a boolean, null and undefined, but no text, no bigint and no object.
func hasFixedSize(current *shimchecker.Type) bool {
	const fixed = shimchecker.TypeFlagsNumberLike | shimchecker.TypeFlagsBooleanLike | shimchecker.TypeFlagsNull |
		shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsVoid

	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return !slices.ContainsFunc(
			current.Types(),
			func(member *shimchecker.Type) bool { return !hasFixedSize(member) },
		)
	default:
		return current.Flags()&fixed != noFlags
	}
}

// inElement records an element that is assigned: at a literal index it makes the
// list at most as long as the literal says, and below the length not longer at
// all. An index that is not proven to be a number can be the length itself.
func (found *growth) inElement(target *shimast.Node) {
	index := skipOuter(target.AsElementAccessExpression().ArgumentExpression)
	list := found.analyzer.variableOf(target.Expression())

	switch {
	case index.Kind == shimast.KindNumericLiteral:
		if list != nil {
			found.atNumber[list] = append(found.atNumber[list], target)
		}
	case !found.analyzer.givesNumber(index):
		found.changes(target.Expression())
	case list != nil && !found.isHidden && found.analyzer.isBelowLength(target, index, list):
		found.inBounds[list] = true
	default:
		found.enlarge(target.Expression())
	}
}

// isBelowLength reports whether the condition of a loop around a node keeps an
// index below the length of a list, and the body does not assign the index.
func (analyzer *Analyzer) isBelowLength(node, index *shimast.Node, list *shimast.Symbol) bool {
	counter := analyzer.variableOf(index)
	if counter == nil {
		return false
	}

	for ; node.Parent != nil && !shimast.IsFunctionLike(node.Parent); node = node.Parent {
		if analyzer.runsBelowLength(node, counter, list) {
			return true
		}
	}

	return false
}

// runsBelowLength reports whether a statement is the body of a loop that keeps a
// variable below the length of a list, and does not assign the variable.
func (analyzer *Analyzer) runsBelowLength(body *shimast.Node, counter, list *shimast.Symbol) bool {
	guard, loopBody := guardOf(body.Parent), body.Parent.Statement
	if guard == nil || loopBody() != body || analyzer.isAssignedIn(counter, body) {
		return false
	}

	return slices.ContainsFunc(conjunctsOf(guard), func(part *shimast.Node) bool {
		sides := lessThan(part)

		return sides.smaller != nil && analyzer.variableOf(sides.smaller) == counter &&
			analyzer.lengthOwner(sides.larger) == list
	})
}

// guardOf is the condition that a for or while statement evaluates in front of
// each round, or nil.
func guardOf(statement *shimast.Node) *shimast.Node {
	switch statement.Kind {
	case shimast.KindForStatement:
		return statement.AsForStatement().Condition
	case shimast.KindWhileStatement:
		return statement.AsWhileStatement().Expression
	default:
		return nil
	}
}

// conjunctsOf are the parts of a condition joined by &&.
func conjunctsOf(condition *shimast.Node) []*shimast.Node {
	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression ||
		condition.AsBinaryExpression().OperatorToken.Kind != shimast.KindAmpersandAmpersandToken {
		return []*shimast.Node{condition}
	}

	return slices.Concat(conjunctsOf(condition.AsBinaryExpression().Left),
		conjunctsOf(condition.AsBinaryExpression().Right))
}

// orderedSides are the two sides of a comparison that puts them in an order. Both are
// nil for any other expression.
type orderedSides struct {
	smaller *shimast.Node
	larger  *shimast.Node
	// canBeEqual says that the comparison is true for equal sides too.
	canBeEqual bool
}

// lessThan are the sides of a comparison with <, <=, > or >=.
func lessThan(comparison *shimast.Node) orderedSides {
	unordered := orderedSides{smaller: nil, larger: nil, canBeEqual: false}

	comparison = skipOuter(comparison)
	if comparison.Kind != shimast.KindBinaryExpression {
		return unordered
	}

	expression := comparison.AsBinaryExpression()
	left, right := skipOuter(expression.Left), skipOuter(expression.Right)

	switch expression.OperatorToken.Kind {
	case shimast.KindLessThanToken:
		return orderedSides{smaller: left, larger: right, canBeEqual: false}
	case shimast.KindLessThanEqualsToken:
		return orderedSides{smaller: left, larger: right, canBeEqual: true}
	case shimast.KindGreaterThanToken:
		return orderedSides{smaller: right, larger: left, canBeEqual: false}
	case shimast.KindGreaterThanEqualsToken:
		return orderedSides{smaller: right, larger: left, canBeEqual: true}
	default:
		return unordered
	}
}

// lengthOwner is the variable whose length an expression reads, or nil.
func (analyzer *Analyzer) lengthOwner(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression || expression.Name().Text() != lengthProperty {
		return nil
	}

	return analyzer.variableOf(expression.Expression())
}

// variableOf is the variable an expression names, or nil.
func (analyzer *Analyzer) variableOf(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression)
	if symbol == nil {
		return nil
	}

	return analyzer.checker.SkipAlias(symbol)
}

// enlarge records that the value of an expression gets an element.
func (found *growth) enlarge(list *shimast.Node) {
	if symbol := found.analyzer.variableOf(list); symbol != nil {
		found.enlarged[symbol] = true
		found.places[symbol] = append(found.places[symbol], list)
		found.captured[symbol] = found.captured[symbol] || found.isHidden && symbol.ValueDeclaration() != nil &&
			!found.analyzer.runsWith(skipOuter(list), symbol.ValueDeclaration())
	} else if field := found.analyzer.ownListField(list); field != nil {
		found.fields[field] = true
		found.ownFields = append(found.ownFields, list)
	} else if function := outerFunction(list); function != nil && found.analyzer.isMadeIn(list, function) {
		found.unnamed = append(found.unnamed, list)
	} else {
		found.reached = append(found.reached, list)
	}
}

func (found *growth) shorten(list *shimast.Node) {
	if symbol := found.analyzer.variableOf(list); symbol != nil {
		found.shortened[symbol] = true
	} else {
		found.unknown = true
	}
}

// inCall follows a call into a function of the project, and knows the functions
// of the standard library that run no other code.
func (found *growth) inCall(call *shimast.Node) {
	analyzer := found.analyzer
	callee := skipOuter(call.Expression())

	if callsBaseClass(call) {
		found.inBaseClass(classAround(call), call)

		return
	}

	if function := analyzer.calledCode(call, callee); function != nil {
		found.inCalled(function)

		return
	}

	name := accessedName(callee)

	switch {
	case analyzer.runsNoCode(call):
	case !analyzer.callsStandardLibrary(call) || !found.knowsArguments(call.Arguments()):
		found.inUnknownCall(call, callee)
	case name == nil:
		found.unknown = found.unknown || !analyzer.isPlainGlobalFunction(callee) ||
			!analyzer.arePrimitive(call.Arguments())
	default:
		found.inMethod(call, callee.Expression(), name.Text())
	}
}

// isPlainGlobalFunction reports whether a call without the name of a member runs a
// global function such as Number or parseInt, which gets no object of the program. The
// type of list.push.bind(list) is that of push, so any other name can stand for a method
// that holds a list.
func (analyzer *Analyzer) isPlainGlobalFunction(callee *shimast.Node) bool {
	return callee.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(callee) &&
		!analyzer.isReplaced(callee.Text())
}

// calledCode is the function of the project that a call runs, or nil.
func (analyzer *Analyzer) calledCode(call, callee *shimast.Node) *shimast.Node {
	if function := analyzer.calledFunction(call, callee); function != nil {
		return function
	}

	return analyzer.ownMethod(callee)
}

// inMethod records what a method of the standard library does.
func (found *growth) inMethod(call, object *shimast.Node, method string) {
	analyzer := found.analyzer

	switch {
	case analyzer.replacedOperationOf(object) != "":
		found.unknown = true
		found.changes(object)
	case analyzer.isArrayLike(analyzer.presentType(object)):
		found.inListMethod(call, object, method)
	case analyzer.isPrimitive(object):
		found.unknown = found.unknown || slices.ContainsFunc(call.Arguments(), analyzer.isOwnObject)
	case analyzer.isKeyedCollection(object):
		found.replaced = true
	default:
		found.unknown = found.unknown || analyzer.isReplaced(method) || !analyzer.isPlainFunctionOf(object, call)
	}
}

// isOwnObject reports whether an argument is an object whose code a method of a text can
// run: neither a function that is written there nor a regular expression.
func (analyzer *Analyzer) isOwnObject(argument *shimast.Node) bool {
	return !analyzer.isPrimitive(argument) && !isFunctionExpression(skipOuter(argument)) &&
		skipOuter(argument).Kind != shimast.KindRegularExpressionLiteral
}

// presentType is the type of an expression whose method is called, without undefined
// and null: a call of a method of these runs nothing or is an error.
func (analyzer *Analyzer) presentType(expression *shimast.Node) *shimchecker.Type {
	const onlyMember = 1

	current := analyzer.checker.GetTypeAtLocation(expression)
	if current == nil || current.Flags()&shimchecker.TypeFlagsUnion == noFlags {
		return current
	}

	present := slices.DeleteFunc(slices.Clone(current.Types()), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsNullable != noFlags
	})
	if len(present) != onlyMember {
		return current
	}

	return present[settings.FirstElement]
}

// isReplaced reports whether the program gives a member of the platform with this name
// another value.
func (analyzer *Analyzer) isReplaced(name string) bool {
	return slices.ContainsFunc(analyzer.accessorsByName()[name], func(code memberCode) bool {
		return code.runs&readAccess != noAccess
	})
}

// runsNoCode reports whether a call is one of a function of the platform, such as
// console.log of Node.js, that is in the list of the functions that end and gets
// only numbers and texts: it runs only code of what it gets, and these have none.
func (analyzer *Analyzer) runsNoCode(call *shimast.Node) bool {
	object := skipOuter(call.Expression())

	if name := accessedName(object); name != nil {
		if analyzer.isReplaced(name.Text()) {
			return false
		}

		object = skipOuter(object.Expression())
	}

	if object.Kind == shimast.KindIdentifier && analyzer.isReplaced(object.Text()) {
		return false
	}

	symbol := analyzer.variableOf(object)
	signature := analyzer.checker.GetResolvedSignature(call)

	if symbol == nil || signature == nil || signature.Declaration() == nil ||
		!analyzer.arePrimitive(call.Arguments()) || !isPlatformSymbol(symbol) {
		return false
	}

	_, isListed := endingFunctions()[listedName(libraryName(signature.Declaration()))]

	return isListed
}

// isPlatformSymbol reports whether only the platform declares a name.
func isPlatformSymbol(symbol *shimast.Symbol) bool {
	return !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return !isPlatformFile(sourceFileOf(declaration))
	})
}

// knowsArguments searches the functions among the arguments of a call. Every
// other argument has to be a value whose code cannot run.
func (found *growth) knowsArguments(arguments []*shimast.Node) bool {
	analyzer := found.analyzer

	for _, argument := range arguments {
		inner := skipOuter(argument)

		switch {
		case isFunctionExpression(inner):
			found.inFunction(inner)
		case argument.Kind == shimast.KindSpreadElement:
			if !analyzer.iteratesPlainly(argument.Expression()) {
				return false
			}
		case analyzer.typeMayBeCallable(analyzer.checker.GetTypeAtLocation(argument)):
			return false
		default:
		}
	}

	return true
}

// arePrimitive reports whether every argument is a number, a text or another
// value that is no object.
func (analyzer *Analyzer) arePrimitive(arguments []*shimast.Node) bool {
	return !slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement || !analyzer.isPrimitive(argument)
	})
}

// inListMethod records what a method of a list changes. A method that turns
// elements into texts can run their code.
func (found *growth) inListMethod(call, list *shimast.Node, method string) {
	analyzer := found.analyzer

	switch method {
	case pushMethod, unshiftMethod:
		if len(call.Arguments()) > settings.EmptyLength {
			found.enlarge(list)
		}
	case spliceMethod:
		found.changes(list)
	case popMethod, shiftMethod:
		found.shorten(list)
	case joinMethod, toStringMember, toLocaleStringMember, sortMethod, toSortedMethod:
		found.unknown = found.unknown || len(call.Arguments()) == settings.EmptyLength &&
			!analyzer.holdsPrimitives(list)
	case "at",
		concatMethod,
		copyWithinMethod,
		entriesMethod,
		everyMethod,
		fillMethod,
		filterMethod,
		findMethod,
		findIndexMethod,
		findLastMethod,
		findLastIndexMethod,
		flatMethod,
		flatMapMethod,
		forEachMethod,
		includesMethod,
		indexOfMethod,
		keysMethod,
		"lastIndexOf",
		mapMethod,
		reduceMethod,
		reduceRightMethod,
		reverseMethod,
		sliceMethod,
		someMethod,
		toReversedMethod,
		toSplicedMethod,
		valuesMethod,
		withMethod:
		// These make no list longer that was there before.
	default:
		found.unknown = true
		found.changes(list)
	}
}

// holdsPrimitives reports whether no element of a list is an object.
func (analyzer *Analyzer) holdsPrimitives(list *shimast.Node) bool {
	return !analyzer.holdsReferences(list)
}

// isKeyedCollection reports whether an expression is a Set or a Map of the
// standard library.
func (analyzer *Analyzer) isKeyedCollection(expression *shimast.Node) bool {
	current := analyzer.presentType(expression)
	if current == nil || current.Symbol() == nil {
		return false
	}

	symbol := current.Symbol()

	return slices.Contains(
		[]string{setTypeName, mapTypeName, readonlySetTypeName, readonlyMapTypeName, weakSetTypeName, weakMapTypeName},
		symbol.Name(),
	) &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// isPlainFunctionOf reports whether a function of a global object of the library
// runs no code of the project: one of Math, Number, String, Date or JSON for
// values that are no objects, or one of Object or Array that reads the names of
// an object or the elements of a list.
func (analyzer *Analyzer) isPlainFunctionOf(object, call *shimast.Node) bool {
	object = skipOuter(object)
	if object.Kind != shimast.KindIdentifier || !analyzer.isGlobalLibrary(object) {
		return false
	}

	name := accessedName(skipOuter(call.Expression())).Text()

	switch object.Text() {
	case mathObject, numberObject, dateObject, stringObject, jsonObject, bigIntObject, "console":
		return analyzer.arePrimitive(call.Arguments())
	case objectTypeName:
		return slices.Contains([]string{keysMethod, "freeze", "isFrozen", "is", "hasOwn"}, name)
	case arrayTypeName:
		return name == isArrayMethod || name == "of" || name == fromMethod &&
			analyzer.iteratesPlainly(call.Arguments()[settings.FirstArgument])
	default:
		return false
	}
}

// canRunAccessor reports whether a use of a field can run a getter or a setter. An
// interface does not say whether the object has one, so the name is enough.
func (analyzer *Analyzer) canRunAccessor(name *shimast.Node, access memberAccess) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration())) {
		return false
	}

	return symbol == nil ||
		len(analyzer.accessorsNamed(name.Text(), access, name.Parent.Expression())) > settings.EmptyLength
}

// holdsAccessor reports whether box[name] can run a getter.
func (analyzer *Analyzer) holdsAccessor(access *shimast.Node) bool {
	accessors, isKnown := analyzer.accessorsOf(access, access.Expression())

	return !isKnown || len(accessors) > settings.EmptyLength
}

// accessorsOf are the places of the program that give a member code which a node runs
// that names no member, such as box[name], { ...box } or a pattern, and whether the
// type of the object says enough to find them. A copy takes every field that the
// object itself has, also one that its type does not name, so each getter in a literal
// counts there. A type such as Record<string, number> says no name at all.
func (analyzer *Analyzer) accessorsOf(node, object *shimast.Node) ([]*shimast.Node, bool) {
	current := analyzer.checker.GetTypeAtLocation(object)
	if saysNothing(current) {
		return nil, false
	}

	access := accessOf(node)
	if analyzer.isArrayLike(current) || node.Kind == shimast.KindSpreadAssignment && access != readAccess {
		return nil, true
	}

	if node.Kind == shimast.KindElementAccessExpression && analyzer.hasEveryName(current) {
		return analyzer.accessorsOfAnyName(access, object), true
	}

	return analyzer.accessorsOfFields(node, object, analyzer.checker.GetPropertiesOfType(current))
}

// accessorsOfAnyName are the places of the program that give the object a member code.
func (analyzer *Analyzer) accessorsOfAnyName(access memberAccess, object *shimast.Node) []*shimast.Node {
	return analyzer.accessorsWhere(func(_ string, code memberCode) bool {
		return code.runs&access != noAccess && analyzer.canServe(code, object)
	})
}

// hasEveryName reports whether a type such as Record<string, number> has fields that it
// does not name.
func (analyzer *Analyzer) hasEveryName(current *shimchecker.Type) bool {
	return len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) > settings.EmptyLength
}

// accessorsOfFields is accessorsOf for a node that uses the fields which the type of
// the object names.
func (analyzer *Analyzer) accessorsOfFields(
	node, object *shimast.Node, fields []*shimast.Symbol,
) ([]*shimast.Node, bool) {
	access := accessOf(node)
	accessors := []*shimast.Node{}

	for _, property := range fields {
		if runsOutside(property, access) {
			return nil, false
		}

		accessors = append(accessors, analyzer.accessorsNamed(property.Name(), access, object)...)
	}

	if copiesFields(node) {
		accessors = append(accessors, analyzer.accessorsWhere(func(name string, code memberCode) bool {
			return code.isCopied(name) && analyzer.canServe(code, object)
		})...)
	}

	return accessors, true
}

// runsOutside reports whether a use of a field runs a getter or a setter of the
// platform or of a package.
func runsOutside(field *shimast.Symbol, access memberAccess) bool {
	return isDeclaredOutside(field) &&
		(access&readAccess != noAccess && field.Flags()&shimast.SymbolFlagsGetAccessor != noFlags ||
			access&writeAccess != noAccess && field.Flags()&shimast.SymbolFlagsSetAccessor != noFlags)
}

// copiesFields reports whether a node reads every field that an object itself has:
// { ...box } does, and a pattern with ...rest.
func copiesFields(node *shimast.Node) bool {
	return node.Kind == shimast.KindSpreadAssignment ||
		node.Kind == shimast.KindObjectBindingPattern &&
			slices.ContainsFunc(node.AsBindingPattern().Elements.Nodes, func(element *shimast.Node) bool {
				return element.AsBindingElement().DotDotDotToken != nil
			})
}

// accessorsWhere are the places that give a member code for which a condition holds, in
// a fixed order.
func (analyzer *Analyzer) accessorsWhere(accepts func(name string, code memberCode) bool) []*shimast.Node {
	accessors := analyzer.accessorsByName()

	var found []*shimast.Node

	for _, name := range slices.Sorted(maps.Keys(accessors)) {
		for _, code := range accessors[name] {
			if accepts(name, code) {
				found = append(found, code.node)
			}
		}
	}

	return found
}

// readName is a field that a pattern takes from an object, or a part of the pattern
// that has no name of its own, with a nil symbol.
type readName struct {
	node   *shimast.Node
	symbol *shimast.Symbol
}

// namesReadBy are the fields that a pattern such as ({ price: last } = box) reads, or
// none when a literal makes an object. The type of the object stands nowhere in the
// pattern, so ...rest and a calculated name have no symbol.
func (analyzer *Analyzer) namesReadBy(literal *shimast.Node) []readName {
	if !isAssignmentTarget(literal) {
		return nil
	}

	properties := literal.AsObjectLiteralExpression().Properties.Nodes
	names := make([]readName, settings.EmptyLength, len(properties))

	for _, property := range properties {
		read := readName{node: property, symbol: nil}
		if name := property.Name(); name != nil && name.Kind != shimast.KindComputedPropertyName {
			read.node = name
			read.symbol = analyzer.checker.GetSymbolAtLocation(name)
		}

		names = append(names, read)
	}

	return names
}

// calculatedName stands for the name of a member that is calculated: it can be
// every name.
const calculatedName = ""

// accessorsNamed are the places of the program that give a member with a name code
// which a use of it runs. The object is the expression or the pattern whose member is
// used, or nil when none names it: code that gives another object a member runs in no use
// of this one.
func (analyzer *Analyzer) accessorsNamed(
	name string, access memberAccess, object *shimast.Node,
) []*shimast.Node {
	accessors := analyzer.accessorsByName()

	var found []*shimast.Node

	for _, code := range slices.Concat(accessors[name], accessors[calculatedName]) {
		if code.runs&access != noAccess && analyzer.canServe(code, object) {
			found = append(found, code.node)
		}
	}

	return found
}

// canServe reports whether a use of a member of an object can run a code. A Proxy runs it
// for its own members only
// (https://tc39.es/ecma262/#sec-proxy-object-internal-methods-and-internal-slots), and a
// decorator gets nothing but its own class
// (https://github.com/tc39/proposal-decorators#detailed-design).
func (analyzer *Analyzer) canServe(code memberCode, object *shimast.Node) bool {
	switch {
	case object == nil:
		return true
	case code.made != nil:
		// The call also gives what the library could have taken from its arguments, which is
		// no Proxy, so only the object that it makes counts.
		return analyzer.canBeOneOf([]*entity{analyzer.givenFlow().madeBy(code.made)}, object)
	case code.class != nil:
		class := analyzer.givenFlow().class(code.class)

		return analyzer.canBeOneOf([]*entity{class.held, class.instance}, object)
	default:
		return code.changed == nil || analyzer.canGiveMembers(code.changed, object)
	}
}

// memberAccess says what a use of a member does with it, or which uses run the code
// of one. To read a field runs only its getter, and to write one only its setter
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinaryget,
// https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinarysetwithowndescriptor).
type memberAccess int

const (
	noAccess    memberAccess = 0
	readAccess  memberAccess = 1
	writeAccess memberAccess = 2
)

// memberCode is a place of the program that gives a member code of its own, and the
// uses that run this code.
type memberCode struct {
	node *shimast.Node
	// changed is the expression of the object that gets the member, or nil when the place
	// does not name it.
	changed *shimast.Node
	// made is the expression that makes the Proxy whose members run the code, and class the
	// class that a decorator changes. Both are nil when the place shows neither.
	made  *shimast.Node
	class *shimast.Node
	runs  memberAccess
}

// isCopied reports whether a copy of an object can run a code that the type does not name.
func (code memberCode) isCopied(name string) bool {
	return name == calculatedName || code.changed != nil || code.node.Kind == shimast.KindGetAccessor &&
		code.node.Parent.Kind == shimast.KindObjectLiteralExpression
}

// accessOf is what the place of a member does with it. Only = and the target of a
// pattern or of a for...of write without a read; +=, ??= and ++ read the member first
// (https://tc39.es/ecma262/#sec-assignment-operators-runtime-semantics-evaluation).
func accessOf(member *shimast.Node) memberAccess {
	if !isWriteTarget(member) {
		return readAccess
	}

	switch parent := withOuter(member).Parent; parent.Kind {
	case shimast.KindBinaryExpression:
		if parent.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
			return writeAccess
		}

		return readAccess | writeAccess
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression, shimast.KindDeleteExpression:
		return readAccess | writeAccess
	default:
		return writeAccess
	}
}

// givenMember is the name of a member that a node can give code which reading, writing
// or calling it runs, and which of these uses do: a getter, a setter, or another value
// for a member of the platform. A Proxy, a decorator and a function that defines
// members can do so for every name.
func (analyzer *Analyzer) givenMember(node *shimast.Node) (string, memberAccess) {
	const everyUse = readAccess | writeAccess

	switch node.Kind {
	case shimast.KindGetAccessor:
		return nameOfAccessor(node), readAccess
	case shimast.KindSetAccessor:
		return nameOfAccessor(node), writeAccess
	case shimast.KindDecorator:
		return calculatedName, everyUse
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		if name := definedName(node); name != nil {
			return name.Text(), everyUse
		}

		if definesEveryMember(node) {
			return calculatedName, everyUse
		}
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		if name := analyzer.replacedMember(node); name != nil {
			return name.Text(), everyUse
		}
	default:
	}

	return calculatedName, noAccess
}

// changedObject is the expression of the object to which a place gives a member: the
// first argument of Object.defineProperty, or the object of a written access. It is nil
// for every other place.
func changedObject(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return node.Expression()
	case shimast.KindIdentifier:
		return definedObject(node)
	default:
		return nil
	}
}

// madeProxy is the expression new Proxy(...) whose class a node names, or nil. Any other
// use of the name Proxy can make one anywhere.
func (analyzer *Analyzer) madeProxy(name *shimast.Node) *shimast.Node {
	if name.Kind != shimast.KindIdentifier || name.Text() != proxyClass || !analyzer.isGlobalLibrary(name) {
		return nil
	}

	if made := withOuter(name).Parent; made.Kind == shimast.KindNewExpression && skipOuter(made.Expression()) == name {
		return made
	}

	return nil
}

// decoratedClass is the class to which a decorator, or the member behind it, belongs, or
// nil.
func decoratedClass(decorator *shimast.Node) *shimast.Node {
	if decorator.Kind != shimast.KindDecorator {
		return nil
	}

	for parent := decorator.Parent; parent != nil; parent = parent.Parent {
		if isClass(parent) {
			return parent
		}
	}

	return nil
}

// definedName is the written name of the member that a call such as
// Object.defineProperty(box, "price", member) defines, or nil.
func definedName(name *shimast.Node) *shimast.Node {
	if name.Text() != definePropertyMethod || definedObject(name) == nil {
		return nil
	}

	arguments := listedCallOf(name.Parent).Arguments()
	if len(arguments) <= settings.SecondArgument || !isWrittenText(skipOuter(arguments[settings.SecondArgument])) {
		return nil
	}

	return skipOuter(arguments[settings.SecondArgument])
}

// definedObject is the object that a call such as Object.defineProperty(box, name, member)
// gives a member, when the name of the function stands in the call, or nil.
func definedObject(name *shimast.Node) *shimast.Node {
	if name.Text() != definePropertyMethod && name.Text() != definePropertiesMethod {
		return nil
	}

	call := listedCallOf(name.Parent)
	if call == nil || len(call.Arguments()) == settings.EmptyLength || hidesArguments(call) {
		return nil
	}

	return call.Arguments()[settings.FirstArgument]
}

// definesEveryMember reports whether a name can be that of a function or an object that
// gives members code whose names stand nowhere.
func definesEveryMember(name *shimast.Node) bool {
	return slices.Contains([]string{
		proxyClass, definePropertyMethod, definePropertiesMethod, "__defineGetter__", "__defineSetter__",
	}, name.Text()) || name.Text() == "create" && definesMembers(name)
}

// replacedMember is the name of the member of the platform or of a package, or of one
// that is not known, which an access gives another value, or nil.
func (analyzer *Analyzer) replacedMember(access *shimast.Node) *shimast.Node {
	name := accessedName(access)
	if name == nil || !isWriteTarget(access) {
		return nil
	}

	if symbol := analyzer.checker.GetSymbolAtLocation(name); symbol != nil && !isDeclaredOutside(symbol) {
		return nil
	}

	return name
}

// nameOfAccessor is the name of a getter or a setter, or calculatedName.
func nameOfAccessor(accessor *shimast.Node) string {
	if accessor.Name().Kind == shimast.KindComputedPropertyName {
		return calculatedName
	}

	return nameText(accessor.Name())
}

// definesMembers reports whether a name is that of Object.create with the members of
// the new object.
func definesMembers(name *shimast.Node) bool {
	call := listedCallOf(name.Parent)

	return call == nil || len(call.Arguments()) > settings.SecondArgument
}

// accessorsByName are the places of the program, by the names of the members, that
// give a member code of its own.
func (analyzer *Analyzer) accessorsByName() map[string][]memberCode {
	if analyzer.accessors != nil {
		return analyzer.accessors
	}

	analyzer.accessors = map[string][]memberCode{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if name, access := analyzer.givenMember(node); access != noAccess {
			analyzer.accessors[name] = append(analyzer.accessors[name], memberCode{
				node: node, changed: changedObject(node), made: analyzer.madeProxy(node),
				class: decoratedClass(node), runs: access,
			})
		}

		node.ForEachChild(visit)

		return false
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	return analyzer.accessors
}

// keepsSize reports whether a list or a text that an expression gives gets no
// larger while the loop runs. Everything that can hold the list outside of the
// function can enlarge it when unknown code runs, also at an await.
func (found *growth) keepsSize(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)
	if found.analyzer.isPrimitive(expression) {
		return found.keepsValue(expression)
	}

	return found.analyzer.replacedOperationOf(expression) == "" && found.keepsValue(expression) &&
		found.keepsHeld(expression)
}

// keepsValue reports whether an expression gives the same value in every round.
func (found *growth) keepsValue(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return true
	case shimast.KindIdentifier:
		return found.isFixed(found.analyzer.variableOf(expression))
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return found.keepsPath(expression)
	default:
		return false
	}
}

// keepsHeld reports whether the list that a variable or a path holds gets no element.
func (found *growth) keepsHeld(expression *shimast.Node) bool {
	if expression.Kind == shimast.KindIdentifier {
		return found.keepsElements(found.analyzer.variableOf(expression)) || found.enlargesOtherLists(expression)
	}

	return found.keepsUnnamed() || found.enlargesOtherLists(expression)
}

// enlargesOtherLists reports whether the program shows for every place where the loop
// makes a list longer that this list is another one than that of an expression
// (canMeet). A call of another program that gives one list twice is stopped by the
// check of checksLength.
func (found *growth) enlargesOtherLists(expression *shimast.Node) bool {
	if found.unknown {
		return false
	}

	places := slices.Concat(found.unnamed, found.reached, found.ownFields)

	for symbol := range found.enlarged {
		if len(found.places[symbol]) == settings.EmptyLength {
			return false
		}

		places = append(places, found.places[symbol]...)
	}

	return !slices.ContainsFunc(places, func(place *shimast.Node) bool {
		return found.analyzer.canMeet(place, expression)
	})
}

// isFixed reports whether a variable from before the loop holds the same value in
// every round.
func (found *growth) isFixed(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && !isInside(symbol.ValueDeclaration(), found.loop) &&
		!found.isAssigned(symbol)
}

// isAssigned reports whether a variable is assigned while the loop runs. Code that
// the search does not know can call every function that assigns it.
func (found *growth) isAssigned(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(found.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		if !isWriteTarget(use) {
			return false
		}

		return isInside(use, found.loop) || found.runs(use) ||
			(found.unknown || found.foreign) && outerFunction(use) != outerFunction(found.loop)
	})
}

// keepsElements reports whether the list a variable holds gets no element.
func (found *growth) keepsElements(symbol *shimast.Symbol) bool {
	switch {
	case found.enlarged[symbol]:
		return false
	case found.analyzer.isOnlyHolder(symbol, found.loop):
		return true
	default:
		return found.keepsUnnamed() || found.enlargesOnlyOthers(symbol)
	}
}

// keepsUnnamed reports whether every list that the loop enlarges is held by one
// variable only, so that no other list gets larger.
func (found *growth) keepsUnnamed() bool {
	if found.unknown || len(found.fields) > settings.EmptyLength || len(found.unnamed) > settings.EmptyLength ||
		len(found.reached) > settings.EmptyLength {
		return false
	}

	for symbol := range found.enlarged {
		if !found.analyzer.isOnlyHolder(symbol, found.loop) {
			return false
		}
	}

	return true
}

// enlargesOnlyOthers reports whether every list that the loop enlarges is another
// one than that of a variable: it was made by the declaration of its own variable,
// behind the list of a parameter or beside another new list, every call in the program
// shows that another parameter or a constant of a module holds it, or only a hidden field of this does. Code can
// reach a field that is only private in TypeScript, so then every call has to show where
// the list of the parameter comes from. A call of another program can give one list
// twice, which the check of checksLimit stops.
func (found *growth) enlargesOnlyOthers(symbol *shimast.Symbol) bool {
	if found.unknown || len(found.reached) > settings.EmptyLength || !found.isInNoField(symbol) ||
		slices.ContainsFunc(found.unnamed, func(list *shimast.Node) bool { return !found.isMadeAfter(list, symbol) }) {
		return false
	}

	for other := range found.enlarged {
		if !found.holdsAnother(other, symbol) {
			return false
		}
	}

	return true
}

// isInNoField reports whether no field that the loop enlarges holds the list of a
// variable.
func (found *growth) isInNoField(symbol *shimast.Symbol) bool {
	for field := range found.fields {
		if !found.analyzer.holdsNewValue(symbol) && !found.analyzer.isHiddenMember(field.ValueDeclaration()) &&
			!found.analyzer.getsOwnLists(symbol) {
			return false
		}
	}

	return true
}

// holdsAnother reports whether an enlarged variable holds another list than a variable
// that the loop reads.
func (found *growth) holdsAnother(enlarged, read *shimast.Symbol) bool {
	if found.holdsMadeAfter(enlarged, read) ||
		found.analyzer.isNeverGiven(enlarged, read) || found.analyzer.isNeverGiven(read, enlarged) {
		return true
	}

	areNew := found.analyzer.holdsNewValue(read) && found.analyzer.holdsNewValue(enlarged)
	if found.captured[enlarged] && !areNew {
		return false
	}

	return areNew || found.isOlderThan(read, enlarged) || found.analyzer.areTwoLists(read, enlarged)
}

// isMadeAfter reports whether a list that the loop enlarges was made after the
// function had got the one of its parameter: the same call has made it.
func (found *growth) isMadeAfter(list *shimast.Node, parameter *shimast.Symbol) bool {
	declaration := parameter.ValueDeclaration()

	return declaration.Kind == shimast.KindParameter &&
		!found.analyzer.isAssignedIn(parameter, declaration.Parent) &&
		found.analyzer.isMadeIn(list, declaration.Parent)
}

// holdsMadeAfter reports the same for a variable, at every place where a list that it
// holds gets an element.
func (found *growth) holdsMadeAfter(variable, parameter *shimast.Symbol) bool {
	return len(found.places[variable]) > settings.EmptyLength &&
		!slices.ContainsFunc(found.places[variable], func(place *shimast.Node) bool {
			return !found.isMadeAfter(place, parameter)
		})
}

// keepsPath reports whether a path such as order.lines or rows[index] gives the
// same value in every round.
func (found *growth) keepsPath(path *shimast.Node) bool {
	path = skipOuter(path)
	for isMemberRead(path) {
		if found.changesStep(path) {
			return false
		}

		path = skipOuter(path.Expression())
	}

	return path.Kind == shimast.KindThisKeyword ||
		path.Kind == shimast.KindIdentifier && found.isFixed(found.analyzer.variableOf(path))
}

// changesStep reports whether one access of a path can give another value in the next
// round.
func (found *growth) changesStep(access *shimast.Node) bool {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return found.changesMember(access)
	}

	return found.changesElement(access)
}

// changesMember reports whether a field can have another value in the next round.
func (found *growth) changesMember(access *shimast.Node) bool {
	return found.unknown || found.written[access.Name().Text()] ||
		found.analyzer.canRunAccessor(access.Name(), readAccess)
}

// changesElement reports whether an access of an element can give another value in the
// next round.
func (found *growth) changesElement(access *shimast.Node) bool {
	return found.unknown || found.elements || found.analyzer.holdsAccessor(access) || !found.keepsIndex(access)
}

// keepsIndex reports whether an access reads the same element in every round.
func (found *growth) keepsIndex(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)

	return index.Kind == shimast.KindNumericLiteral || index.Kind == shimast.KindStringLiteral ||
		found.analyzer.isPrimitive(index) && found.isFixed(found.analyzer.variableOf(index))
}
