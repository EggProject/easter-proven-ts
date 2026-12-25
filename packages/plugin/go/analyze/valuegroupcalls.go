package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// groupCall is a call, a new expression or a tagged template with the groups
// of what it gets.
type groupCall struct {
	node      *shimast.Node
	callee    *shimast.Node
	receiver  *valueGroup
	result    *valueGroup
	arguments []*shimast.Node
	// skipped is how many parameters come before the first argument: a tag gets
	// the texts of its template first.
	skipped int
}

// resultOf reads a call once, and is the group of its result.
func (reader *groupReader) resultOf(node *shimast.Node) *valueGroup {
	if known, found := reader.values[node]; found {
		return known
	}

	call := &groupCall{
		node: node, callee: calleeOf(node), arguments: nil, skipped: settings.EmptyLength, receiver: nil,
		result: newValueGroup(),
	}
	reader.values[node] = call.result

	if node.Kind == shimast.KindTaggedTemplateExpression {
		call.skipped = singleArgument
		if template := node.AsTaggedTemplateExpression().Template; template.Kind == shimast.KindTemplateExpression {
			call.arguments = templateValues(template)
		}
	} else {
		call.arguments = node.Arguments()
	}

	switch {
	case node.Kind == shimast.KindNewExpression:
		call.receiver = call.result
	case call.callee.Kind == shimast.KindSuperKeyword:
		call.receiver = reader.thisGroup(call.callee)
	case isMemberAccess(call.callee):
		call.receiver = reader.groupOf(call.callee.Expression())
	default:
	}

	reader.called(call)

	return call.result
}

func isMemberAccess(node *shimast.Node) bool {
	return node.Kind == shimast.KindPropertyAccessExpression || node.Kind == shimast.KindElementAccessExpression
}

// called finds what a call runs.
func (reader *groupReader) called(call *groupCall) {
	analyzer := reader.analyzer

	switch declaration := analyzer.projectCallee(call.node); {
	case declaration != nil:
		reader.projectCall(call, declaration)
	case analyzer.declaredInStandardLibrary(call.node):
		reader.standardCall(call)
	case analyzer.makesPlainObject(call.node):
	default:
		reader.unseenCall(call)
	}
}

// projectCall applies what a function of the project can do.
func (reader *groupReader) projectCall(call *groupCall, declaration *shimast.Node) {
	analyzer := reader.analyzer
	effects := analyzer.calledEffects(call.node, declaration)
	disturbed := &effects.disturbed
	function := analyzer.functionValue(call.callee)

	reader.runs(call, function, disturbed)
	reader.usedBy(call, effects)

	if function == nil && !isMemberAccess(call.callee) && !analyzer.namesClass(call.callee) &&
		call.callee.Kind != shimast.KindSuperKeyword {
		// The function is a value: it reaches what it captured.
		reader.unseen(reader.groupOf(call.callee))
	}

	joinGroups(call.result, reader.nestedClass(call.callee))
	reader.copied(reader.nestedClass(call.callee), call.result)
	joinGroups(append(reader.disturbedArguments(call, disturbed),
		reader.disturbedBy(call, call.receiver, disturbed.receiver))...)
}

// usedBy records who has the receiver and the arguments of a call after it.
func (reader *groupReader) usedBy(call *groupCall, effects *functionEffects) {
	if call.receiver != call.result {
		reader.usedValue(call, call.receiver, effects.receiver, call.callee)
	}

	spread := false

	for index, argument := range call.arguments {
		effect := effects.at(index + call.skipped)

		if spread = spread || isSpread(argument); spread {
			effect = effects.onAnyArgument()
		}

		reader.usedValue(call, reader.argumentGroup(argument), effect, argument)
	}
}

func (reader *groupReader) usedValue(
	call *groupCall, group *valueGroup, effect parameterEffect, place *shimast.Node,
) {
	if group == nil {
		return
	}

	reader.applied(group, effect)

	if effect.kept != nil {
		group.lost(effect.kept)
	}

	if effect.awaited != nil && !settlesHere(reader.analyzer, call.node, reader.scope) {
		group.lost(reader.heldAt(place))
	}

	if effect.returned {
		reader.copied(group, call.result)
	}

	if effect.enclosed {
		reader.flow(group, call.result, enclosedFlow, nil)
	}
}

// runs applies what a function does to other values than its arguments. The
// body of one written in the function read is read as a part of it, so that
// is known here.
func (reader *groupReader) runs(call *groupCall, function *shimast.Node, disturbed *disturbance) {
	reader.throws = reader.throws || disturbed.throws

	if function != nil && function != reader.scope && reader.inScope(function) {
		joinGroups(call.result, reader.resultGroup(function))
		reader.copied(reader.resultGroup(function), call.result)

		return
	}

	reader.others = reader.others || disturbed.others

	if disturbed.gives {
		joinGroups(call.result, reader.outside)
		reader.copied(reader.outside, call.result)
	}
}

// disturbedArguments applies what a call can do to its arguments, and returns
// the linked ones. An argument after a spread can go to every parameter.
func (reader *groupReader) disturbedArguments(call *groupCall, disturbed *disturbance) []*valueGroup {
	linked := make([]*valueGroup, settings.EmptyLength, len(call.arguments)+singleArgument)
	spread := false

	for index, argument := range call.arguments {
		value := disturbed.at(index + call.skipped)

		if spread = spread || isSpread(argument); spread {
			value = disturbed.from(index + call.skipped)
		}

		linked = append(linked, reader.disturbedBy(call, reader.argumentGroup(argument), value))
	}

	return linked
}

// nestedClass is the group of a class written in the function read that a
// new expression makes an object of.
func (reader *groupReader) nestedClass(callee *shimast.Node) *valueGroup {
	if !reader.analyzer.namesClass(callee) {
		return nil
	}

	if group := reader.symbolGroup(reader.symbolOf(callee)); group != reader.outside {
		return group
	}

	return nil
}

// disturbedBy applies what a call can do to one value it gets, and returns
// the group of the value when it can share an object with another one of the
// call afterwards.
func (reader *groupReader) disturbedBy(call *groupCall, group *valueGroup, value valueDisturbance) *valueGroup {
	if group == nil {
		return nil
	}

	value.held = value.held || reader.outlives(call, value)
	value.asserted = value.asserted && (value.returned || value.held)
	group.disturb(value)

	if value.returned {
		joinGroups(call.result, group)
	}

	if !value.linked {
		return nil
	}

	return group
}

// outlives reports whether a value a call gets can be reached after it by a
// way that is not followed: a promise nobody waits for here, or a result that
// is an object although its type says that it is none.
func (reader *groupReader) outlives(call *groupCall, value valueDisturbance) bool {
	return value.later && !settlesHere(reader.analyzer, call.node, reader.scope) ||
		value.returned && reader.hidesResult(call.node)
}

// hidesResult reports whether the type of a call says that it gives no
// object: a function that returns one can have such a type, through any.
func (reader *groupReader) hidesResult(node *shimast.Node) bool {
	return !reader.analyzer.isReference(node)
}

func (reader *groupReader) argumentGroup(argument *shimast.Node) *valueGroup {
	if argument.Kind == shimast.KindSpreadElement {
		return reader.groupOf(argument.Expression())
	}

	return reader.groupOf(argument)
}

// unseenCall gives everything to code that is not visible. A value whose
// type comes from outside the project is left to that code.
func (reader *groupReader) unseenCall(call *groupCall) {
	reader.unseen(call.receiver, reader.groupOf(call.callee))
	joinGroups(call.result, reader.outside)
	reader.copied(reader.outside, call.result)
	reader.copied(call.receiver, call.result)

	for _, argument := range call.arguments {
		if argument.Kind == shimast.KindSpreadElement ||
			!reader.analyzer.outsideClass(reader.analyzer.checker.GetTypeAtLocation(argument)) {
			reader.unseen(reader.argumentGroup(argument))

			if !reader.heldWeakly(call, argument) {
				reader.argumentGroup(argument).lost(invisiblePlace())
			}
		}
	}
}

// heldWeakly reports whether an argument is the target or the token of a
// FinalizationRegistry, which does not keep them.
func (reader *groupReader) heldWeakly(call *groupCall, argument *shimast.Node) bool {
	return reader.analyzer.declaredInStandardLibrary(call.node) &&
		standardFunctionOf(reader.analyzer.checker.GetResolvedSignature(call.node).Declaration()).owner ==
			finalizationRegistry && !slices.ContainsFunc(call.arguments, isSpread) &&
		slices.Index(call.arguments, argument) != singleArgument
}

// standardCall applies what a function of the standard library does. A
// function that is not listed counts as code that is not visible.
func (reader *groupReader) standardCall(call *groupCall) {
	function := standardFunctionOf(reader.analyzer.checker.GetResolvedSignature(call.node).Declaration())
	effect := standardEffectOf(function, call.node)

	if effect == standardUnseen {
		reader.unseenCall(call)

		return
	}

	if effect == standardChanges {
		reader.changedByStandard(call, function)
	}

	reader.overriddenRun(call)

	reader.standardRuns(call, function)
	reader.overriddenStandard(call, function)

	given := reader.givenToStandard(call, effect)
	if reader.analyzer.isReference(call.node) {
		joinGroups(call.result, given)
		reader.copied(given, call.result)
	}

	if effect == standardChanges {
		reader.storedByStandard(call, function)
	}

	reader.runCallbacks(call, given)

	if runsLater(function) {
		reader.holdCallbacks(call)
	}
}

// standardEffect is what a function of the standard library does.
type standardEffect int

const (
	// standardUnseen is a function that is not listed.
	standardUnseen standardEffect = iota
	// standardReads only reads what it gets.
	standardReads
	// standardChanges changes its receiver, or its first argument
	// (firstArgumentWriters).
	standardChanges
)

func standardEffectOf(function standardFunction, node *shimast.Node) standardEffect {
	var reads bool

	switch {
	case node.Kind == shimast.KindNewExpression:
		reads = slices.Contains(readingConstructors(), function.owner)
	case changesByName(function):
		return standardChanges
	case function.owner == reflectNamespace:
		reads = slices.Contains(reflectReaders(), function.name) || isFieldReader(function)
	case function.owner == "":
		reads = slices.Contains(readingFunctions(), function.name)
	default:
		reads = function.owner == readonlyArrayTypeName ||
			slices.Contains(readingOwners(), function.owner) && !slices.Contains(runningOwners(), function.owner)
	}

	if reads {
		return standardReads
	}

	return standardUnseen
}

// changesByName reports whether a function of the standard library is listed
// as one that changes its receiver or its first argument.
func changesByName(function standardFunction) bool {
	return slices.Contains(firstArgumentWriters()[function.owner], function.name) ||
		function.owner == arrayTypeName && slices.Contains(arrayWriters(), function.name) ||
		slices.Contains(collections(), function.owner) && slices.Contains(collectionWriters(), function.name)
}

func isArrayOwner(owner string) bool { return owner == arrayTypeName || owner == readonlyArrayTypeName }

// readingConstructors make a new object that at most holds what they get.
func readingConstructors() []string {
	return []string{
		arrayConstructor, "BooleanConstructor", dateConstructor, "ErrorConstructor", mapConstructor,
		numberConstructor, objectConstructor, "PromiseConstructor", "RangeErrorConstructor",
		"RegExpConstructor", "SetConstructor", "StringConstructor", "SyntaxErrorConstructor",
		"TypeErrorConstructor", "WeakMapConstructor", "WeakSetConstructor", "WeakRefConstructor",
	}
}

// isFieldReader reports whether a function is Reflect.get, which runs no other
// code of the project than a getter.
func isFieldReader(function standardFunction) bool {
	return function.owner == reflectNamespace && function.name == readingTrap
}

// reflectReaders are the functions of Reflect that run no function they get.
func reflectReaders() []string {
	return []string{"getOwnPropertyDescriptor", "getPrototypeOf", "has", "isExtensible", "ownKeys"}
}

// runningOwners are the iterators: going on with one runs the code that
// makes its values.
func runningOwners() []string {
	return []string{"AsyncGenerator", "AsyncIterator", "Generator", "Iterator", "IteratorObject"}
}

// runsLater reports whether a function runs its callbacks after it returned.
func runsLater(function standardFunction) bool {
	return function.owner == promiseTypeName || function.owner == "PromiseLike"
}

func (reader *groupReader) changedByStandard(call *groupCall, function standardFunction) {
	if len(firstArgumentWriters()[function.owner]) == settings.EmptyLength {
		if call.receiver != nil {
			call.receiver.change()
		}

		return
	}

	// The accessors of the target and of the sources run, too.
	reader.unseenAccessors(call)

	targets := writtenArguments(function, call.arguments).targets

	for _, argument := range targets {
		if target := reader.argumentGroup(argument); target != nil {
			target.change()
			target.root().asserted = true
		}
	}
}

// storedByStandard records what a function of the standard library stores in
// its receiver, or in its first argument.
func (reader *groupReader) storedByStandard(call *groupCall, function standardFunction) {
	switch {
	case len(firstArgumentWriters()[function.owner]) > settings.EmptyLength:
		written := writtenArguments(function, call.arguments)
		for _, target := range written.targets {
			reader.storedInto(reader.argumentGroup(target), written.values)
		}

		if len(written.targets) == settings.EmptyLength {
			reader.storedInto(nil, written.values)
		}
	case function.name == insertComputedMethod:
		// What the callback returns is stored, and not the callback.
		reader.stored(call.result, call.receiver, call.node)
		reader.storedInto(call.receiver, call.arguments[:min(singleArgument, len(call.arguments))])
	case storesArguments(call):
		reader.storedInto(call.receiver, call.arguments)
	default:
	}
}

// storedInto records values that are stored in an object; one that is not known
// can outlive the call.
func (reader *groupReader) storedInto(container *valueGroup, values []*shimast.Node) {
	for _, value := range values {
		if group := reader.argumentGroup(value); container == nil {
			group.lost(reader.unproven(value))
		} else {
			reader.stored(group, container, spreadValue(value))
		}
	}
}

// spreadValue is the value a spread argument spreads, or the argument itself.
func spreadValue(argument *shimast.Node) *shimast.Node {
	if isSpread(argument) {
		return argument.Expression()
	}

	return argument
}

func (reader *groupReader) unseenAccessors(call *groupCall) {
	if !reader.analyzer.accessorsChange(getterMember) && !reader.analyzer.accessorsChange(setterMember) {
		return
	}

	for _, argument := range call.arguments {
		reader.unseen(reader.argumentGroup(argument))
	}
}

// standardRuns handles the code of the project a function of the standard
// library runs without getting it as a function: getters, toJSON, an
// iterator, the conversion of an object to a number or a text.
func (reader *groupReader) standardRuns(call *groupCall, function standardFunction) {
	reader.throws = reader.throws || !isArrayOwner(function.owner) && function.owner != mathObject

	for _, run := range reader.analyzer.standardRunsOf(call.node, function) {
		reader.implicitly(reader.groupOf(run.object), run.functions)
	}

	switch {
	case function.owner == jsonObject:
		reader.writtenAsText(call)
	case call.node.Kind == shimast.KindNewExpression, slices.Contains(iteratingFunctions(), function.name):
		reader.iteratedArguments(call)
	case function.owner == objectConstructor, function.name == cloneFunction, isFieldReader(function):
		reader.unseenAccessors(call)
	default:
		reader.converts(call, function)
	}
}

// converts handles what a function converts to a number or a text.
func (reader *groupReader) converts(call *groupCall, function standardFunction) {
	switch {
	case function.owner == reflectNamespace:
		// It converts the key only.
		reader.convertedPositions(call)
	case isArrayOwner(function.owner):
		reader.convertedElements(call, function.name)
	case !convertsNothing(function):
		reader.convertedArguments(call)
	default:
	}
}

// overriddenRun applies what the functions of the project do that can be in the
// place of a member of a value the library uses.
func (reader *groupReader) overriddenRun(call *groupCall) {
	disturbed := reader.analyzer.overridden()
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws

	for _, group := range append([]*valueGroup{call.receiver}, reader.argumentGroups(call)...) {
		if group != nil {
			group.disturb(disturbed.receiver)
		}
	}
}

func (reader *groupReader) argumentGroups(call *groupCall) []*valueGroup {
	groups := make([]*valueGroup, settings.EmptyLength, len(call.arguments)+singleArgument)
	for _, argument := range call.arguments {
		groups = append(groups, reader.argumentGroup(argument))
	}

	return groups
}

// convertsNothing reports whether a function of the standard library
// converts none of its arguments to a number or a text.
func convertsNothing(function standardFunction) bool {
	return function.owner == "Console" || function.owner == promiseTypeName ||
		slices.Contains(collections(), function.owner)
}

// writtenAsText handles JSON, which runs toJSON and the getters of what it
// writes.
func (reader *groupReader) writtenAsText(call *groupCall) {
	if reader.analyzer.hasMember(memberKey{name: "toJSON", kind: calledMember}) {
		// What toJSON stores is known (standardRunsOf).
		reader.unseen(reader.argumentGroups(call)...)
	}

	reader.unseenAccessors(call)
}

// convertedPositions handles the arguments of a method of an array that are
// converted to a number (at, slice), and the key that a function of Reflect
// gets. An element and an object are not converted.
func (reader *groupReader) convertedPositions(call *groupCall) {
	for index, argument := range call.arguments {
		parameter := reader.analyzer.parameterType(call.node, index)
		if !isSpread(argument) && parameter != nil && !reader.analyzer.isReferenceType(parameter) {
			reader.converted(argument)
		}
	}
}

// convertedElements handles what a method of an array converts or reads of
// its elements and its arguments.
func (reader *groupReader) convertedElements(call *groupCall, method string) {
	reader.convertedPositions(call)

	spreadable := memberKey{name: symbolNameSign + "isConcatSpreadable", kind: getterMember}
	if method == "concat" && reader.analyzer.hasMember(spreadable) {
		reader.unseen(append(reader.argumentGroups(call), call.receiver)...)
	}

	if convertsElements(method, len(call.arguments)) && reader.analyzer.holdsReferences(call.callee.Expression()) {
		reader.unseen(call.receiver)
	}
}

func (reader *groupReader) convertedArguments(call *groupCall) {
	for _, argument := range call.arguments {
		if !isSpread(argument) && !reader.isCallback(argument) {
			reader.converted(argument)
		}
	}
}

// iteratingFunctions go through an argument with its iterator.
func iteratingFunctions() []string {
	return []string{"from", "fromEntries", groupByMethod, "all", "allSettled", "any", "race"}
}

func (reader *groupReader) iteratedArguments(call *groupCall) {
	for _, argument := range call.arguments {
		if argument.Kind != shimast.KindSpreadElement && !reader.isCallback(argument) &&
			reader.analyzer.isReference(argument) && reader.analyzer.iterationRuns(argument) {
			reader.unseen(reader.groupOf(argument))
		}
	}
}

// convertsElements reports whether a method of an array converts the
// elements to texts.
func convertsElements(name string, arguments int) bool {
	return name == "join" || name == "toString" || name == "toLocaleString" ||
		(name == sortMethod || name == toSortedMethod) && arguments == settings.EmptyLength
}

// overriddenStandard handles a method of the project that can be in the
// place of a method of the standard library: of a class that extends Array or
// Map.
func (reader *groupReader) overriddenStandard(call *groupCall, function standardFunction) {
	key := memberKey{name: function.name, kind: calledMember}
	if call.receiver == nil || call.node.Kind != shimast.KindCallExpression || reader.isNamespace(call.callee) ||
		!reader.analyzer.hasMember(key) {
		return
	}

	disturbed := reader.analyzer.disturbanceByName(key)
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws
	call.receiver.disturb(disturbed.receiver)

	for index, argument := range call.arguments {
		reader.disturbedBy(call, reader.argumentGroup(argument), disturbed.at(index))
	}

	receiver := reader.analyzer.checker.GetTypeAtLocation(call.callee.Expression())
	for _, member := range reader.analyzer.fitting(key, receiver) {
		reader.usedBy(call, reader.analyzer.effectsBehind(member))
	}
}

// givenToStandard joins what a function of the standard library can put
// together: its receiver, the values it gets and its result. A function that
// gives no object and changes nothing puts nothing together.
func (reader *groupReader) givenToStandard(call *groupCall, effect standardEffect) *valueGroup {
	if effect != standardChanges && !reader.analyzer.isReference(call.node) &&
		!slices.ContainsFunc(call.arguments, reader.isCallback) {
		return nil
	}

	given := newValueGroup()

	for _, group := range reader.groupsGiven(call) {
		joinGroups(given, group)
		reader.partOf(group, given)
		reader.copied(group, given)
	}

	return given
}

// groupsGiven are the receiver and the arguments that are values for a
// function of the standard library, and no function it runs.
func (reader *groupReader) groupsGiven(call *groupCall) []*valueGroup {
	var groups []*valueGroup
	if !reader.isNamespace(call.callee) {
		groups = append(groups, call.receiver)
	}

	stores := storesArguments(call)

	for _, argument := range call.arguments {
		if stores || !reader.isCallback(argument) {
			groups = append(groups, reader.argumentGroup(argument))
		}
	}

	return groups
}

// isCallback reports whether an argument is a function: its type can be
// called.
func (reader *groupReader) isCallback(argument *shimast.Node) bool {
	return argument.Kind != shimast.KindSpreadElement && reader.analyzer.isCallable(argument)
}

// isNamespace reports whether a function belongs to a global object of the
// standard library, such as Object or Math.
func (reader *groupReader) isNamespace(callee *shimast.Node) bool {
	if !isMemberAccess(callee) || skipOuter(callee.Expression()).Kind != shimast.KindIdentifier {
		return false
	}

	symbol := reader.symbolOf(skipOuter(callee.Expression()))

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration()))
}

// storesArguments reports whether a function of the standard library stores
// its arguments in its receiver and does not run them.
func storesArguments(call *groupCall) bool {
	if call.callee.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	method := call.callee.Name().Text()
	_, stores := arrayChangeArguments()[method]

	return stores || slices.Contains(collectionStores(), method)
}

// runCallbacks handles the functions among the arguments of a function of the
// standard library: it gives them values of the group given.
func (reader *groupReader) runCallbacks(call *groupCall, given *valueGroup) {
	if storesArguments(call) {
		return
	}

	for _, argument := range call.arguments {
		if reader.analyzer.takesFunction(call.node, argument) {
			reader.runCallback(call, argument, given)
		}

		if reader.analyzer.hidesByGuard(argument) {
			reader.hiddenByGuard(argument, given)
		}
	}
}

// hiddenByGuard handles a type guard that gives the values it lets through
// another type.
func (reader *groupReader) hiddenByGuard(guard *shimast.Node, given *valueGroup) {
	joinGroups(reader.outside, given)

	if !reader.analyzer.provesPredicate(reader.analyzer.functionValue(guard)) {
		given.lost(reader.unproven(guard))
	}
}

// holdCallbacks handles callbacks that run after the call.
func (reader *groupReader) holdCallbacks(call *groupCall) {
	for _, argument := range call.arguments {
		if group := reader.groupOf(argument); reader.isCallback(argument) && group != nil {
			group.hold()
			group.lost(reader.heldAt(argument))
		}
	}
}

func (reader *groupReader) runCallback(call *groupCall, argument *shimast.Node, given *valueGroup) {
	function := reader.analyzer.functionValue(argument)

	switch {
	case function == nil:
		reader.unseen(given, reader.argumentGroup(argument))
		joinGroups(call.result, reader.outside)
		reader.copied(reader.outside, call.result)

		if !reader.analyzer.getsNoObject(argument) {
			given.lost(invisiblePlace())
		}
	case function == skipOuter(argument):
		reader.callbacks[function] = true

		for _, parameter := range function.Parameters() {
			reader.bind(parameter.Name(), given)
		}

		joinGroups(call.result, reader.resultGroup(function))
		reader.copied(reader.resultGroup(function), call.result)
	default:
		reader.runNamedCallback(call, function, given)
	}
}

func (reader *groupReader) runNamedCallback(call *groupCall, function *shimast.Node, given *valueGroup) {
	effects := reader.analyzer.effectsOf(function)
	disturbed := &effects.disturbed
	reader.runs(call, function, disturbed)
	reader.usedValue(call, given, effects.onAnyArgument(), call.callee)
	reader.disturbedBy(call, given, disturbed.from(settings.FirstElement))
}

// makesPlainObject reports whether a new expression makes an object of a
// class of the project that runs no code: it has no constructor, extends no
// class, and its fields start with values that are written there.
func (analyzer *Analyzer) makesPlainObject(node *shimast.Node) bool {
	if node.Kind != shimast.KindNewExpression || !analyzer.namesClass(skipOuter(node.Expression())) {
		return false
	}

	class := analyzer.valueSymbol(skipOuter(node.Expression())).ValueDeclaration()

	return analyzer.isProjectFile(sourceFileOf(class)) && class.ClassLikeData().HeritageClauses == nil &&
		!slices.ContainsFunc(class.Members(), func(member *shimast.Node) bool {
			return isInstanceField(member) && member.Initializer() != nil && !isPlainValue(member.Initializer())
		})
}

// isPlainValue reports whether an expression makes a new value and runs no
// code.
func isPlainValue(node *shimast.Node) bool {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		return !isIncrement(node) && isPlainValue(node.AsPrefixUnaryExpression().Operand)
	case shimast.KindArrayLiteralExpression:
		return all(node.Elements(), isPlainValue)
	case shimast.KindObjectLiteralExpression:
		return all(node.Properties(), func(property *shimast.Node) bool {
			return property.Kind == shimast.KindPropertyAssignment &&
				property.Name().Kind != shimast.KindComputedPropertyName && isPlainValue(property.Initializer())
		})
	case shimast.KindNewExpression:
		return isEmptyCollection(node)
	default:
		return slices.Contains(plainLiterals(), node.Kind)
	}
}

func isEmptyCollection(node *shimast.Node) bool {
	constructor := skipOuter(node.Expression())

	return len(node.Arguments()) == settings.EmptyLength && constructor.Kind == shimast.KindIdentifier &&
		slices.Contains(collections(), constructor.Text())
}

func plainLiterals() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword, shimast.KindBigIntLiteral,
	}
}

// runsInScope reports whether a call runs a function written inside the
// function read: that function can reach the variables around it.
func (reader *groupReader) runsInScope(call *shimast.Node) bool {
	function := reader.analyzer.functionValue(calleeOf(call))

	return function != nil && function != reader.scope && reader.inScope(function)
}

// changedBy are the groups of the receiver and of the arguments a call can
// change.
func (reader *groupReader) changedBy(call *shimast.Node, disturbed *disturbance) []*valueGroup {
	var changed []*valueGroup

	add := func(node *shimast.Node, value valueDisturbance) {
		if group := reader.argumentGroup(node); value.changed && group != nil {
			changed = append(changed, group.root())
		}
	}

	if callee := calleeOf(call); isMemberAccess(callee) {
		add(callee.Expression(), disturbed.receiver)
	}

	spread := false

	for index, argument := range call.Arguments() {
		if spread = spread || argument.Kind == shimast.KindSpreadElement; spread {
			add(argument, disturbed.from(index))
		} else {
			add(argument, disturbed.at(index))
		}
	}

	return changed
}
