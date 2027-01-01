package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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

	if made := analyzer.constructionOf(call.node); made != nil {
		reader.construct(call, made)

		return
	}

	switch declaration := analyzer.projectCallee(call.node); {
	case declaration != nil && !reader.isGiven(call.callee):
		reader.projectCall(call, declaration)
	case analyzer.declaredInStandardLibrary(call.node) && analyzer.namesLibrary(call.callee):
		reader.standardCall(call)
	default:
		reader.unseenCall(call)

		if analyzer.declaredInStandardLibrary(call.node) {
			// It can still be the function that the library declares.
			reader.standardCall(call)
		}
	}
}

// construct applies what the fields and the constructors of a class do that a
// new expression or super(...) runs.
func (reader *groupReader) construct(call *groupCall, made *construction) {
	analyzer := reader.analyzer

	if made.unseen || made.library != nil && !analyzer.declaredInStandardLibrary(call.node) {
		reader.unseenCall(call)

		return
	}

	effects := analyzer.constructionEffects(made, nil)
	disturbed := &effects.disturbed

	if made.library != nil {
		reader.standardCall(call)
	}

	reader.runs(call, nil, disturbed)
	reader.usedBy(call, effects)

	if !analyzer.namesClass(call.callee) && call.callee.Kind != shimast.KindSuperKeyword &&
		reader.inScope(analyzer.constructedBy(call.node)) {
		// The class is a value: it reaches what it captured.
		reader.unseen(reader.groupOf(call.callee))
	}

	joinGroups(call.result, reader.nestedClass(call.callee))
	reader.copied(reader.nestedClass(call.callee), call.result)
	joinGroups(append(reader.disturbedArguments(call, disturbed),
		reader.disturbedBy(call, call.receiver, disturbed.receiver))...)
}

// projectCall applies what a function of the project can do.
func (reader *groupReader) projectCall(call *groupCall, declaration *shimast.Node) {
	analyzer := reader.analyzer
	effects := analyzer.calledEffects(call.node, declaration)
	disturbed := &effects.disturbed
	function := analyzer.functionValue(call.callee)

	reader.runs(call, function, disturbed)
	reader.usedBy(call, effects)
	reader.argumentsGoUnder(call, declaration, effects)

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

// goesOn reports whether a call can still run when the function that is read
// ends.
func (reader *groupReader) goesOn(call *shimast.Node, abandoned bool) bool {
	return !settlesHere(reader.analyzer, call, reader.scope) ||
		canAbandon(call, abandoned) && reader.analyzer.isFailureIgnored(call)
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

	if effect.awaited != nil && reader.goesOn(call.node, effect.abandoned) {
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
	arguments := argumentsOf(call.node)

	for index, argument := range call.arguments {
		value := reader.analyzer.disturbedArgument(disturbed, arguments, index+call.skipped)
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

	value.abandoned = value.later && value.changed && canAbandon(call.node, value.abandoned)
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
	return value.outlasts(reader.analyzer, call.node, reader.scope) ||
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
	joinGroups(call.result, reader.outside)
	reader.copied(reader.outside, call.result)
	reader.copied(call.receiver, call.result)

	given := reader.isGiven(call.callee)
	if given {
		reader.handOver(append(reader.argumentGroups(call), reader.groupOf(call.callee))...)
	} else {
		reader.unseen(call.receiver, reader.groupOf(call.callee))
	}

	for _, argument := range call.arguments {
		if !isSpread(argument) &&
			reader.analyzer.outsideClass(reader.analyzer.checker.GetTypeAtLocation(argument)) {
			continue
		}

		if !given {
			reader.unseen(reader.argumentGroup(argument))
		}

		reader.leftTo(call, argument)
	}
}

// leftTo records that the function a call runs, which is not known, can keep an
// argument.
func (reader *groupReader) leftTo(call *groupCall, argument *shimast.Node) {
	if !reader.heldWeakly(call, argument) {
		reader.argumentGroup(argument).lost(invisiblePlace())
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

// isGiven reports whether an expression names a parameter of the function
// read: the caller chooses the function it stands for.
func (reader *groupReader) isGiven(node *shimast.Node) bool {
	node = skipOuter(node)
	if node.Kind != shimast.KindIdentifier || !shimast.IsFunctionLike(reader.scope) {
		return false
	}

	symbol := reader.symbolOf(node)

	return symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindParameter &&
		symbol.ValueDeclaration().Parent == reader.scope && symbol.ValueDeclaration().Initializer() == nil
}

// handOver records that a function the function read gets as an argument runs,
// and which values it gets.
func (reader *groupReader) handOver(groups ...*valueGroup) {
	reader.hands, reader.throws = true, true

	for _, group := range groups {
		if group != nil {
			group.root().handed = true
		}
	}
}

// standardCall applies what a function of the standard library does. A
// function that is not listed counts as code that is not visible.
func (reader *groupReader) standardCall(call *groupCall) {
	function := standardFunctionOf(reader.analyzer.checker.GetResolvedSignature(call.node).Declaration())
	effect := standardEffectOf(function, call.node)

	if effect == standardUnseen {
		reader.unseenCall(call)
		reader.givesBack(call, reader.givenToStandard(call, effect))

		return
	}

	if effect == standardChanges {
		reader.changedByStandard(call, function)
	}

	reader.standardRuns(call, function)
	reader.overriddenStandard(call, function)

	given := reader.givenToStandard(call, effect)
	reader.givesBack(call, given)

	if effect == standardChanges {
		reader.storedByStandard(call, function)
	}

	reader.runCallbacks(call, given)

	if runsLater(function) {
		reader.holdCallbacks(call)
	}
}

// givesBack records that the result of a function of the standard library can be, or
// hold, what it gets: steps.next() gives an element of the list that steps came from.
func (reader *groupReader) givesBack(call *groupCall, given *valueGroup) {
	if reader.analyzer.isReference(call.node) && !reader.analyzer.copiesArgument(call.node) {
		joinGroups(call.result, given)
		reader.copied(given, call.result)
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
		numberConstructor, objectConstructor, promiseConstructor, "RangeErrorConstructor",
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
	return []string{"getOwnPropertyDescriptor", getPrototypeMethod, "has", "isExtensible", "ownKeys"}
}

// runningOwners are the iterators: going on with one runs the code that
// makes its values.
func runningOwners() []string {
	return []string{
		asyncGeneratorTypeName, asyncIteratorInterface, generatorTypeName, iteratorInterface, iteratorTypeName,
	}
}

// runsLater reports whether a function runs its callbacks after it returned.
func runsLater(function standardFunction) bool {
	return function.owner == promiseTypeName || function.owner == promiseLikeName || function.name == fromAsyncMethod
}

func (reader *groupReader) changedByStandard(call *groupCall, function standardFunction) {
	if len(firstArgumentWriters()[function.owner]) == settings.EmptyLength {
		if call.receiver != nil {
			call.receiver.change()
		}

		return
	}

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
	case reader.storesArguments(call):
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

// standardRuns handles the code of the project a function of the standard
// library runs without getting it as a function: getters, toJSON, an
// iterator, the conversion of an object to a number or a text.
func (reader *groupReader) standardRuns(call *groupCall, function standardFunction) {
	reader.throws = reader.throws || !isArrayOwner(function.owner) && function.owner != mathObject

	for _, run := range reader.analyzer.standardRunsOf(call.node, function) {
		reader.implicitly(reader.groupOf(run.object), run.functions)
	}

	if isArrayOwner(function.owner) || function.owner == reflectNamespace {
		reader.convertedPositions(call)
	}

	values := reader.libraryValues(call)
	reader.goneThrough(call, function, values)
	reader.ranByLibrary(values, reader.kindsOfCall(call, function)...)
}

// kindsOfCall are the kinds of members that a call of the standard library runs.
func (reader *groupReader) kindsOfCall(call *groupCall, function standardFunction) []memberKind {
	kinds := slices.Clone(runKinds(function))

	if isConstructorOwner(function.owner) && isMemberAccess(call.callee) && !reader.isNamespace(call.callee) {
		// A static method makes its result with the class it is called on.
		kinds = append(kinds, speciesMember)
	}

	if convertsElements(function, len(call.arguments)) {
		kinds = append(kinds, convertedMember)
	}

	return kinds
}

// goneThrough handles the iterators that a function of the standard library
// runs.
func (reader *groupReader) goneThrough(call *groupCall, function standardFunction, values []*shimast.Node) {
	goesThrough := iterates(call.node, function)
	// console.table goes through a collection.
	if goesThrough || function.owner == consoleTypeName {
		disturbed := reader.analyzer.disturbedByIterator(values)
		reader.ranFor(values, &disturbed)
	}

	if goesThrough {
		reader.iteratedArguments(call)
	}
}

// libraryValues are the values a function of the standard library uses.
func (reader *groupReader) libraryValues(call *groupCall) []*shimast.Node {
	var values []*shimast.Node

	if call.node.Kind == shimast.KindCallExpression && isMemberAccess(call.callee) && !reader.isNamespace(call.callee) {
		values = append(values, call.callee.Expression())
	}

	return append(values, call.arguments...)
}

// returnsObject reports whether a function written in the project can return an
// object: Object.groupBy converts it to a text, and a promise calls its then.
func (analyzer *Analyzer) returnsObject(function *shimast.Node) bool {
	return slices.ContainsFunc(analyzer.callSignatures(analyzer.checker.GetTypeAtLocation(function)),
		func(signature *shimchecker.Signature) bool {
			result := shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature)

			return result == nil || result.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags ||
				analyzer.isReferenceType(result)
		})
}

// runsNothing reports whether an expression makes an object that has no
// function of the project: a regular expression, a date, or a literal of values
// that are no objects or such objects; or names a constant that starts with a
// regular expression or a date.
func (analyzer *Analyzer) runsNothing(node *shimast.Node) bool {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindRegularExpressionLiteral:
		return true
	case shimast.KindArrayLiteralExpression:
		return all(node.Elements(), analyzer.runsNoPart)
	case shimast.KindObjectLiteralExpression:
		return all(node.Properties(), analyzer.fieldRunsNothing)
	case shimast.KindNewExpression:
		return analyzer.makesPlainValue(calleeOf(node))
	case shimast.KindIdentifier:
		symbol := analyzer.valueSymbol(node)

		return symbol != nil && isConstant(symbol) && analyzer.startsPlain(symbol.ValueDeclaration().Initializer())
	default:
		return false
	}
}

func (analyzer *Analyzer) fieldRunsNothing(property *shimast.Node) bool {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		return analyzer.runsNoPart(property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return !analyzer.canBeObject(property.Name())
	default:
		return false
	}
}

// makesPlainValue reports whether a class is that of the dates or of the
// regular expressions of the library.
func (analyzer *Analyzer) makesPlainValue(class *shimast.Node) bool {
	return class.Kind == shimast.KindIdentifier &&
		slices.Contains([]string{dateObject, regularExpressionName}, class.Text()) && analyzer.isLibraryName(class)
}

func (analyzer *Analyzer) startsPlain(value *shimast.Node) bool {
	return value != nil && !isWrittenLiteral(skipOuter(value)) && analyzer.runsNothing(value)
}

func (analyzer *Analyzer) runsNoPart(node *shimast.Node) bool {
	return !isSpread(node) && (!analyzer.canBeObject(node) || analyzer.runsNothing(node))
}

// isWrittenLiteral reports whether an expression is an array or an object
// literal, which can get other parts later, or another name.
func isWrittenLiteral(node *shimast.Node) bool {
	return node.Kind == shimast.KindArrayLiteralExpression || node.Kind == shimast.KindObjectLiteralExpression ||
		node.Kind == shimast.KindIdentifier
}

// runKinds are the members of the project that a function of the standard
// library can run besides an iterator. A function that is not listed can run
// the conversions and the accessors.
func runKinds(function standardFunction) []memberKind {
	switch {
	case isArrayOwner(function.owner) && function.name == concatMethod:
		return []memberKind{elementsMember, speciesMember, spreadableMember}
	case slices.Contains(setMethods(), function.name) && slices.Contains(setOwners(), function.owner):
		return []memberKind{setMember, iteratorMember, nextMember}
	}

	kinds, listed := ownerKinds()[function.owner]
	if !listed {
		return []memberKind{convertedMember, readMember}
	}

	return kinds
}

const consoleTypeName = "Console"

// fromAsyncMethod goes on with an iterator, and runs its callback, after it
// returned.
const fromAsyncMethod = "fromAsync"

// isConstructorOwner reports whether an interface of the standard library
// declares the static methods of a class: ArrayConstructor.
func isConstructorOwner(owner string) bool { return strings.HasSuffix(owner, "Constructor") }

// ownerKinds are the members that the functions of one owner can run.
func ownerKinds() map[string][]memberKind {
	elements := []memberKind{elementsMember, speciesMember}
	texts := []memberKind{convertedMember, readMember, matchMember, speciesMember}
	promises := []memberKind{promiseMember, speciesMember}
	fields := []memberKind{convertedMember, readMember, writeMember}

	kinds := map[string][]memberKind{
		arrayTypeName: elements, readonlyArrayTypeName: elements,
		stringTypeName: texts, regularExpressionName: texts,
		promiseTypeName: promises, promiseLikeName: promises, promiseConstructor: promises,
		objectConstructor: fields, reflectNamespace: fields,
		jsonObject: {jsonMember, readMember, convertedMember},
		// %j writes JSON.
		consoleTypeName: {convertedMember, readMember, jsonMember, elementsMember, stackMember, streamMember},
	}
	for _, owner := range append(collections(), readonlyMapTypeName, readonlySetTypeName) {
		kinds[owner] = nil
	}

	return kinds
}

func setOwners() []string { return []string{setTypeName, readonlySetTypeName} }

// setMethods are the methods of a set that use another collection.
func setMethods() []string {
	return []string{
		"union", "intersection", "difference", "symmetricDifference", "isSubsetOf", "isSupersetOf", "isDisjointFrom",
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
	return function.owner == consoleTypeName || function.owner == promiseTypeName ||
		function.owner == promiseConstructor ||
		slices.Contains(collections(), function.owner)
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

// iterates reports whether a function of the standard library goes through an
// argument with its iterator.
func iterates(node *shimast.Node, function standardFunction) bool {
	return node.Kind == shimast.KindNewExpression ||
		slices.Contains([]string{
			fromMethod, fromAsyncMethod, fromEntriesMethod, groupByMethod, "all", "allSettled", "any", "race",
			preciseSumMethod,
		}, function.name) ||
		calleeOf(node).Kind == shimast.KindSuperKeyword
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
func convertsElements(function standardFunction, arguments int) bool {
	name := function.name

	return isArrayOwner(function.owner) && (name == joinMethod || name == convertMethod || name == localeTextMethod ||
		(name == sortMethod || name == toSortedMethod) && arguments == settings.EmptyLength)
}

// overriddenStandard handles a method of the project that can be in the
// place of a method of the standard library: of a class that extends Array or
// Map.
func (reader *groupReader) overriddenStandard(call *groupCall, function standardFunction) {
	if call.node.Kind == shimast.KindNewExpression || call.callee.Kind == shimast.KindSuperKeyword {
		reader.ranByConstructor(call)
	} else if call.node.Kind == shimast.KindCallExpression {
		reader.ranByMembers(call, function.name)
	}
}

// ranByMembers applies what the functions of the project do that can be the
// member of the standard library a call names.
func (reader *groupReader) ranByMembers(call *groupCall, name string) {
	disturbed := reader.analyzer.disturbedByMethod(call.callee, name)
	// A function given as an argument is read here, but not one in a spread array.
	reader.others = reader.others || disturbed.others ||
		disturbed.hands && slices.ContainsFunc(call.arguments, isSpread)
	reader.throws = reader.throws || disturbed.throws
	call.receiver.disturb(disturbed.receiver)

	for index, argument := range call.arguments {
		reader.disturbedBy(call, reader.argumentGroup(argument),
			reader.analyzer.disturbedArgument(&disturbed, call.arguments, index))
	}

	if call.receiver != nil && !reader.isNamespace(call.callee) {
		reader.usedByMembers(call, name)
	}
}

// usedByMembers applies what the functions of the project do with the receiver
// and the arguments that can be the member a call names.
func (reader *groupReader) usedByMembers(call *groupCall, name string) {
	receiver := reader.analyzer.checker.GetTypeAtLocation(call.callee.Expression())
	for _, member := range reader.analyzer.named(memberKey{name: name, kind: calledMember}, receiver) {
		reader.usedBy(call, reader.analyzer.effectsOfOther(member, receiver))
	}
}

// ranByConstructor applies the methods with which the constructor of a
// collection puts its elements in: the class made can have its own, and the
// project can put one into the prototype.
func (reader *groupReader) ranByConstructor(call *groupCall) {
	kind := libraryMember
	if reader.analyzer.isLibraryName(call.callee) {
		kind = placedMember
	}

	reader.ranByLibraryUnder(call, kind, setMethod, "add")
}

// ranByLibraryUnder applies the methods of the project under some names to the
// object a constructor of the library makes.
func (reader *groupReader) ranByLibraryUnder(call *groupCall, kind memberKind, names ...string) {
	for _, name := range names {
		disturbed := reader.analyzer.disturbanceByName(reader.analyzer.shownFor(
			memberKey{name: name, kind: kind}, reader.analyzer.checker.GetTypeAtLocation(call.node)))
		// An element the method gets can be a function.
		reader.others = reader.others || disturbed.others || disturbed.hands
		call.receiver.disturb(disturbed.receiver)

		for _, group := range reader.argumentGroups(call) {
			group.disturb(disturbed.from(settings.FirstElement))
		}
	}
}

// disturbedByMethod is what the functions of the project do that can be in the
// place of a method of the library. A method of a global object of the
// library, or of a text or a number, is replaced only by a function put there.
// toLocaleString of a text runs its toString (ECMAScript, Object.prototype.toLocaleString).
func (analyzer *Analyzer) disturbedByMethod(callee *shimast.Node, name string) disturbance {
	kind := libraryMember
	if !isMemberAccess(callee) || analyzer.isNamespace(callee) || !analyzer.canBeObject(callee.Expression()) {
		kind = placedMember
	}

	owners := analyzer.ownersOfMethod(callee)

	disturbed := analyzer.disturbanceByName(analyzer.shownFor(memberKey{name: name, kind: kind}, owners...))
	if name == localeTextMethod {
		converted := analyzer.disturbanceByName(
			analyzer.shownFor(memberKey{name: convertMethod, kind: kind}, owners...))
		disturbed = disturbed.joined(&converted)
	}

	disturbed.others = disturbed.others ||
		disturbed.closes && (!isMemberAccess(callee) || analyzer.holdsMembers(callee.Expression()))

	return disturbed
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

	stores := reader.storesArguments(call)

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
	return reader.analyzer.isNamespace(callee)
}

func (analyzer *Analyzer) isNamespace(callee *shimast.Node) bool {
	return isMemberAccess(callee) && analyzer.isLibraryName(skipOuter(callee.Expression()))
}

// isLibraryName reports whether an expression is the name of a global value
// of the standard library that the project does not replace.
func (analyzer *Analyzer) isLibraryName(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier && inStandardLibrary(analyzer.valueSymbol(node)) &&
		!analyzer.isPlacedOver(node.Text(), analyzer.globalObjectTypes())
}

// namesLibrary reports whether the callee of a call names the function itself
// that the library declares: a global function or class, a member the library
// declares, or a constant that stands for one. A variable, a parameter and a
// field only have the type of a function of the library; every function of the
// project can have it, too.
func (analyzer *Analyzer) namesLibrary(callee *shimast.Node) bool {
	callee = skipOuter(callee)

	switch callee.Kind {
	case shimast.KindSuperKeyword:
		return true
	case shimast.KindIdentifier:
		return analyzer.isLibraryName(callee) || analyzer.namesLibraryConstant(callee)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		_, known := analyzer.accessedName(callee)

		return known && inStandardLibrary(analyzer.valueSymbol(memberNameOf(callee)))
	default:
		return false
	}
}

// namesLibraryConstant reports whether a name is a constant that gets a member
// of a global object of the library: const { max } = Math.
func (analyzer *Analyzer) namesLibraryConstant(name *shimast.Node) bool {
	symbol := analyzer.valueSymbol(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind == shimast.KindBindingElement {
		return isPlainElement(declaration) && analyzer.takenFromLibrary(declaration.Parent.Parent)
	}

	if !isConstant(symbol) {
		return false
	}

	value := declaration.Initializer()

	return value != nil && isMemberAccess(value) && analyzer.isNamespace(value) && analyzer.namesLibrary(value)
}

// isPlainElement reports whether a part of an object pattern is the member
// under a written name, without a default value.
func isPlainElement(element *shimast.Node) bool {
	return element.Parent.Kind == shimast.KindObjectBindingPattern && element.Initializer() == nil &&
		(element.PropertyName() == nil || element.PropertyName().Kind == shimast.KindIdentifier)
}

// takenFromLibrary reports whether a constant is declared with a global object
// of the library: const { max } = Math.
func (analyzer *Analyzer) takenFromLibrary(variable *shimast.Node) bool {
	return variable.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(variable) &&
		variable.Initializer() != nil && analyzer.isLibraryName(variable.Initializer())
}

// storesArguments reports whether a function of the standard library stores
// its arguments in its receiver and does not run them.
func (reader *groupReader) storesArguments(call *groupCall) bool {
	if !isMemberAccess(call.callee) {
		return false
	}

	method, _ := reader.analyzer.accessedName(call.callee)
	_, stores := arrayChangeArguments()[method]

	return stores || slices.Contains(collectionStores(), method)
}

// runCallbacks handles the functions among the arguments of a function of the
// standard library: it gives them values of the group given.
func (reader *groupReader) runCallbacks(call *groupCall, given *valueGroup) {
	if reader.storesArguments(call) {
		return
	}

	for _, argument := range call.arguments {
		if reader.analyzer.runsArgument(call, argument) {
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

// runsArgument reports whether a function of the library can run an argument.
func (analyzer *Analyzer) runsArgument(call *groupCall, argument *shimast.Node) bool {
	if call.node.Kind == shimast.KindTaggedTemplateExpression {
		return analyzer.isCallable(argument) || analyzer.hidesType(argument)
	}

	return analyzer.takesFunction(call.node, argument) || analyzer.canTakeFunction(call, argument)
}

// canTakeFunction reports whether an argument whose type is hidden can be a
// function that the callee runs: TypeScript resolves such a call to the first
// overload, and another one can take a function there ("a".replace("a", value)).
func (analyzer *Analyzer) canTakeFunction(call *groupCall, argument *shimast.Node) bool {
	position := slices.Index(call.arguments, argument)

	return !isSpread(argument) && analyzer.hidesType(argument) && slices.ContainsFunc(
		analyzer.callSignatures(analyzer.checker.GetTypeAtLocation(call.callee)),
		func(signature *shimchecker.Signature) bool {
			parameters := shimchecker.Signature_parameters(signature)

			return position < len(parameters) &&
				analyzer.isCallableType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameters[position]))
		})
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

	reader.changedReceiver(call, argument, function)

	switch {
	case function == nil:
		groups := append(reader.argumentGroups(call), given)
		if reader.isGiven(argument) {
			reader.handOver(groups...)
		} else {
			reader.unseen(groups...)
		}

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

// changedReceiver applies what a callback does to its this: the argument
// after it, as in values.forEach(callback, receiver).
func (reader *groupReader) changedReceiver(call *groupCall, argument, function *shimast.Node) {
	index := slices.Index(call.arguments, argument) + singleArgument
	if function == nil || function.Kind == shimast.KindArrowFunction || index >= len(call.arguments) {
		return
	}

	effects := reader.analyzer.effectsOf(function)
	for _, receiver := range call.arguments[index:] {
		reader.usedValue(call, reader.argumentGroup(receiver), effects.receiver, receiver)
		reader.disturbedBy(call, reader.argumentGroup(receiver), effects.disturbed.receiver)
	}
}

func (reader *groupReader) runNamedCallback(call *groupCall, function *shimast.Node, given *valueGroup) {
	effects := reader.analyzer.effectsOf(function)
	disturbed := &effects.disturbed
	reader.runs(call, function, disturbed)
	reader.usedValue(call, given, effects.onAnyArgument(), call.callee)
	reader.disturbedBy(call, given, disturbed.from(settings.FirstElement))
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

	for index, argument := range call.Arguments() {
		add(argument, reader.analyzer.disturbedArgument(disturbed, call.Arguments(), index))
	}

	return changed
}
