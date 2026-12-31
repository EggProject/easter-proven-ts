package analyze

import (
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// askedMember is a member of a value that is an array, or of another one.
type askedMember struct {
	// receiver is the type of the value, where it makes one of the functions count.
	receiver *shimchecker.Type
	key      memberKey
	ofArray  bool
}

// namedFunctions are the functions that a member with a name can run: in every
// object, and only in one of a type that fits (fittingMembers). Most names have none of
// the second kind, and then all receivers share the answer.
type namedFunctions struct {
	// written are those that the project puts into a known object under a name that is not
	// known, and elsewhere is the same without them, or nil when there is none
	// (behindHolder).
	written   map[*shimast.Node][]memberFunction
	elsewhere *namedFunctions
	always    []memberFunction
	byType    []memberFunction
}

// named are the functions of the project that a member with a name can run.
// Only the name counts. A type is no proof that a function is not behind it:
// TypeScript compares types by their structure, and any, an assertion, a type
// predicate, an overload, the bivariant parameter of a method or a function of
// the library that puts members into an object (Object.assign, Object.create)
// gives an object a type that does not show what it has. An array is the
// exception (placeInArray): a loop over one would else run every iterator.
func (analyzer *Analyzer) named(key memberKey, receiver *shimchecker.Type) []memberFunction {
	behind := analyzer.candidatesFor(key, receiver)
	if len(behind.byType) == settings.EmptyLength {
		return behind.always
	}

	index := analyzer.memberIndex()

	asked := askedMember{key: key, ofArray: analyzer.isArrayReceiver(receiver), receiver: receiver}
	if known, found := index.named[asked]; found {
		return known
	}

	functions := behind.always
	if fitting := analyzer.fittingMembers(behind.byType, receiver); len(fitting) > settings.EmptyLength {
		functions = slices.Concat(functions, fitting)
	}

	index.named[asked] = functions

	return functions
}

// candidatesFor finds the functions of named, once for all receivers. All names share those
// that are under no known name.
func (analyzer *Analyzer) candidatesFor(key memberKey, receiver *shimchecker.Type) *namedFunctions {
	index := analyzer.memberIndex()
	ofArray := analyzer.isArrayReceiver(receiver)

	unnamed := memberKey{name: anyName, kind: key.kind}
	if strings.HasPrefix(key.name, symbolNameSign) {
		unnamed.name = symbolNameSign
	}

	if len(index.functions[key]) == settings.EmptyLength {
		key = unnamed
	}

	asked := askedMember{key: key, ofArray: ofArray, receiver: nil}

	behind, found := index.behind[asked]
	if !found {
		if key == unnamed {
			behind = analyzer.candidates(index.under(key), key.name, ofArray)
		} else {
			behind = analyzer.candidates(index.functions[key], key.name, ofArray).with(
				analyzer.candidatesFor(unnamed, receiver))
		}

		index.behind[asked] = behind
	}

	return behind
}

func (analyzer *Analyzer) candidates(members []memberFunction, name string, inArrays bool) *namedFunctions {
	var functions []memberFunction

	for _, member := range members {
		if !member.given && member.fitsName(name) {
			functions = append(functions, member)
		}
	}

	behind := analyzer.placed(functions, inArrays)
	if len(behind.written) > settings.EmptyLength {
		behind.elsewhere = analyzer.placed(
			slices.DeleteFunc(functions, analyzer.memberIndex().isInKnownObject), inArrays)
	}

	return behind
}

// with adds the functions under no known name to those under one, which are never in written.
func (behind *namedFunctions) with(unnamed *namedFunctions) *namedFunctions {
	joined := &namedFunctions{
		written: unnamed.written, elsewhere: nil,
		always: joinedMembers(behind.always, unnamed.always), byType: joinedMembers(behind.byType, unnamed.byType),
	}
	if unnamed.elsewhere != nil {
		joined.elsewhere = behind.with(unnamed.elsewhere)
	}

	return joined
}

// joinedMembers is a list after another one, and no copy where one of them is empty.
func joinedMembers(first, second []memberFunction) []memberFunction {
	switch settings.EmptyLength {
	case len(first):
		return second
	case len(second):
		return first
	default:
		return slices.Concat(first, second)
	}
}

// placed sorts functions by the objects that can have them.
func (analyzer *Analyzer) placed(functions []memberFunction, inArrays bool) *namedFunctions {
	behind := &namedFunctions{
		always: nil, byType: nil, written: map[*shimast.Node][]memberFunction{}, elsewhere: nil,
	}

	for _, member := range functions {
		behind.add(member, analyzer.placeOf(member, inArrays))

		if analyzer.memberIndex().isInKnownObject(member) {
			behind.written[member.object] = append(behind.written[member.object], member)
		}
	}

	behind.always, behind.byType = slices.Clip(behind.always), slices.Clip(behind.byType)

	return behind
}

// isInKnownObject reports whether the project writes a function under a name that is not
// known into an object that is, and into no other one that the project moves members to.
func (index *memberIndex) isInKnownObject(member memberFunction) bool {
	return member.unnamed && member.object != nil && !index.movesInto(member)
}

func (behind *namedFunctions) add(member memberFunction, place memberPlace) {
	switch place {
	case inEveryObject:
		behind.always = append(behind.always, member)
	case inFittingObjects:
		behind.byType = append(behind.byType, member)
	default:
	}
}

// fittingMembers are the functions that an object of the type of the receiver can have.
func (analyzer *Analyzer) fittingMembers(functions []memberFunction, receiver *shimchecker.Type) []memberFunction {
	var fitting []memberFunction

	// Few of many functions fit, so the list is not copied first.
	for _, member := range functions {
		made := member.into
		if made == nil {
			made = analyzer.typeOfOwner(ownerOf(member))
		}

		if analyzer.canReach(member, made, receiver) {
			fitting = append(fitting, member)
		}
	}

	return fitting
}

// memberPlace says which of the objects that are asked for can have a function.
type memberPlace int

const (
	inNoObject memberPlace = iota
	// inFittingObjects is for objects of a type that fits (fittingMembers).
	inFittingObjects
	inEveryObject
)

// placeOf is the place of a function among the values that have the type of an array,
// or among all others.
func (analyzer *Analyzer) placeOf(member memberFunction, inArrays bool) memberPlace {
	switch {
	case inArrays:
		return analyzer.placeInArray(member)
	case member.unnamed && member.into != nil:
		return inFittingObjects
	default:
		return inEveryObject
	}
}

// placeInArray is the place of a function among the values that have the type of an
// array: the project puts it into an object of the library, or an assertion or a copy
// hides the object it is written in.
func (analyzer *Analyzer) placeInArray(member memberFunction) memberPlace {
	index := analyzer.memberIndex()

	switch {
	case member.into != nil:
		return inFittingObjects
	case member.trap || member.inherits || index.reachesLibrary(member):
		return inEveryObject
	}

	owner := ownerOf(member)

	switch {
	case owner == nil || analyzer.isGivenToAny(owner):
		return inEveryObject
	case index.loose[owner.Symbol()]:
		return inFittingObjects
	default:
		return inNoObject
	}
}

// typeOfOwner is the type of the objects that a class or an object literal makes.
func (analyzer *Analyzer) typeOfOwner(owner *shimast.Node) *shimchecker.Type {
	if isClass(owner) {
		return analyzer.checker.GetDeclaredTypeOfSymbol(owner.Symbol())
	}

	return analyzer.checker.GetTypeAtLocation(owner)
}

// ownerOf is the class or the object literal that a member is written in, or nil.
func ownerOf(member memberFunction) *shimast.Node {
	owner := member.owner
	if owner == nil && member.declaration != nil {
		owner = member.declaration.Parent
	}

	if owner == nil {
		return nil
	}

	switch owner.Kind {
	case shimast.KindPropertyDeclaration, shimast.KindPropertyAssignment, shimast.KindConstructor:
		owner = owner.Parent
	default:
	}

	if !isClass(owner) && owner.Kind != shimast.KindObjectLiteralExpression {
		return nil
	}

	return owner
}

// isGivenToAny reports whether an object literal is written where a value of
// type any is asked for.
func (analyzer *Analyzer) isGivenToAny(owner *shimast.Node) bool {
	if owner.Kind != shimast.KindObjectLiteralExpression {
		return false
	}

	expected := analyzer.checker.GetContextualType(owner, noFlags)

	return expected != nil && expected.Flags()&shimchecker.TypeFlagsAny != noFlags
}

// standsInArray reports whether a member of the project can belong to an array.
func (index *memberIndex) standsInArray(member memberFunction) bool {
	return member.declaration == nil || member.trap || member.inherits || index.reachesLibrary(member)
}

// fits reports whether an object of the type of an owner can be a value of
// another type. An owner whose object is copied into others, or gets a type
// that it does not have, fits every type.
func (analyzer *Analyzer) fits(owner, receiver *shimchecker.Type) bool {
	if owner == nil || receiver == nil || analyzer.memberIndex().loose[owner.Symbol()] {
		return true
	}

	return analyzer.hasMembersOf(owner, receiver)
}

// hasMembersOf reports whether an object of one type has every member that
// another type requires.
func (analyzer *Analyzer) hasMembersOf(owner, receiver *shimchecker.Type) bool {
	if receiver.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(receiver.Types(), func(member *shimchecker.Type) bool {
			return analyzer.isReferenceType(member) && analyzer.hasMembersOf(owner, member)
		})
	}

	return all(shimchecker.Checker_getPropertiesOfType(analyzer.checker, analyzer.checker.GetApparentType(receiver)),
		func(required *shimast.Symbol) bool { return analyzer.hasRequired(owner, required) })
}

// hasRequired reports whether a type has a member that another type requires.
// Only the class that declares a private member, and its subclasses, have it.
func (analyzer *Analyzer) hasRequired(owner *shimchecker.Type, required *shimast.Symbol) bool {
	if required.Flags()&shimast.SymbolFlagsOptional != noFlags {
		return true
	}

	found := analyzer.checker.GetPropertyOfType(owner, required.Name())
	declaration := required.ValueDeclaration()

	return found != nil && !analyzer.isOtherValue(found, required) &&
		(declaration == nil || !isHiddenMember(declaration) || found.ValueDeclaration() == declaration)
}

// isOtherValue reports whether a member has no value for one that has to be a
// number, a string or another value that is no object.
func (analyzer *Analyzer) isOtherValue(found, required *shimast.Symbol) bool {
	wanted := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, required)
	given := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, found)

	return wanted.Flags()&shimchecker.TypeFlagsPrimitive != noFlags &&
		given.Flags()&(shimchecker.TypeFlagsPrimitive|shimchecker.TypeFlagsObject) != noFlags &&
		!analyzer.checker.IsTypeAssignableTo(given, wanted)
}

// isHiddenMember reports whether a member is private or protected.
func isHiddenMember(declaration *shimast.Node) bool {
	return declaration.ModifierFlags()&(shimast.ModifierFlagsPrivate|shimast.ModifierFlagsProtected) != noFlags ||
		declaration.Name() != nil && declaration.Name().Kind == shimast.KindPrivateIdentifier
}

// collectLoose records the objects whose members another object can get, and
// those an assertion gives a type they do not have.
func (analyzer *Analyzer) collectLoose(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindSpreadAssignment:
		analyzer.collectCopied(node.Expression(), node.Parent)
	case shimast.KindPropertyAssignment:
		if nameOfMember(node) == prototypeName {
			analyzer.collectCopied(node.Initializer(), node.Parent)
		}
	case shimast.KindCallExpression:
		analyzer.collectAssigned(node)
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		analyzer.collectAsserted(node)
	case shimast.KindTypePredicate:
		analyzer.collectPromised(node)
	default:
	}
}

// collectAssigned records the objects whose members Object.assign copies.
func (analyzer *Analyzer) collectAssigned(call *shimast.Node) {
	if analyzer.objectWriter(call) != assignMethod || len(call.Arguments()) == settings.EmptyLength {
		return
	}

	for _, source := range call.Arguments()[singleArgument:] {
		analyzer.collectCopied(source, call.Arguments()[settings.FirstElement])
	}
}

// collectCopied records that an object gets the members of another one.
func (analyzer *Analyzer) collectCopied(source, target *shimast.Node) {
	given := analyzer.checker.GetTypeAtLocation(source)

	analyzer.loosen(given)
	analyzer.collectRetyped(retyping{from: given, to: analyzer.checker.GetTypeAtLocation(target), literal: false})
}

// collectPromised records the type that a predicate without a proof gives.
func (analyzer *Analyzer) collectPromised(predicate *shimast.Node) {
	promised := predicate.AsTypePredicateNode().Type
	if promised != nil && !analyzer.provesPredicate(predicate.Parent) {
		analyzer.effects.members.promised = append(
			analyzer.effects.members.promised, analyzer.checker.GetTypeAtLocation(promised))
		analyzer.collectUnseen(analyzer.checker.GetTypeAtLocation(promised))
	}
}

func (analyzer *Analyzer) collectAsserted(node *shimast.Node) {
	source := analyzer.checker.GetTypeAtLocation(skipOuter(node))

	target := analyzer.checker.GetTypeAtLocation(node)
	if source == nil || target == nil || assertedType(node) == nil {
		return
	}

	if target.Flags()&shimchecker.TypeFlagsAny != noFlags || !analyzer.checker.IsTypeAssignableTo(source, target) {
		analyzer.loosen(source)
		analyzer.collectClaimed(source, target)
		analyzer.collectRetyped(retyping{
			from: source, to: target, literal: skipOuter(node).Kind == shimast.KindObjectLiteralExpression,
		})
	}
}

// collectRetyped records an assertion between types that an object can have.
func (analyzer *Analyzer) collectRetyped(assertion retyping) {
	index := analyzer.memberIndex()
	if analyzer.isObjectType(assertion.from) && analyzer.isObjectType(assertion.to) &&
		!slices.Contains(index.retyped, assertion) {
		index.retyped = append(index.retyped, assertion)
	}
}

// isObjectType reports whether a type can be the one of an object.
func (analyzer *Analyzer) isObjectType(current *shimchecker.Type) bool {
	shown := analyzer.shownType(current)

	return shown == nil || analyzer.isReferenceType(shown)
}

func (analyzer *Analyzer) loosen(current *shimchecker.Type) {
	switch {
	case current == nil:
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		for _, member := range current.Types() {
			analyzer.loosen(member)
		}
	case current.Symbol() != nil:
		analyzer.effects.members.loose[current.Symbol()] = true
	default:
	}
}

// implicitMembers are the functions of the project that a value of a type can
// run without a call, under one of the names.
func (analyzer *Analyzer) implicitMembers(
	current *shimchecker.Type, kind memberKind, names ...string,
) []memberFunction {
	var functions []memberFunction

	if !analyzer.isReferenceType(current) {
		return nil
	}

	for _, name := range names {
		functions = append(functions, analyzer.named(memberKey{name: name, kind: kind}, current)...)
	}

	return functions
}

func (analyzer *Analyzer) conversionFunctions(value *shimast.Node) []memberFunction {
	// An assertion gives the value another type and no other functions.
	return analyzer.conversionsOf(analyzer.checker.GetTypeAtLocation(skipOuter(value)))
}

// conversionsOf are the functions that converting a value of a type can run.
// Only Array.prototype.toString runs join (ECMAScript), so a join counts where
// the type has one, or where an array can have it.
func (analyzer *Analyzer) conversionsOf(current *shimchecker.Type) []memberFunction {
	joins := current != nil && analyzer.checker.GetPropertyOfType(current, joinMethod) != nil

	return slices.DeleteFunc(analyzer.implicitMembers(current, calledMember, conversionNames()...),
		func(member memberFunction) bool {
			if joins || analyzer.memberIndex().standsInArray(member) {
				return false
			}

			name, known := analyzer.nameWrittenIn(member.declaration)

			return known && name == joinMethod
		})
}

// iterationMembers are the functions that iterating a value of a type can run. The
// iterator of the library steps through an array, and it is another object.
func (analyzer *Analyzer) iterationMembers(current *shimchecker.Type) []memberFunction {
	functions := analyzer.implicitMembers(current, calledMember, iteratorNames()...)
	steps := analyzer.implicitMembers(current, calledMember, nextNames()...)

	steps = slices.DeleteFunc(steps, func(step memberFunction) bool {
		if step.trap || step.inherits {
			// A class that extends Iterator steps through itself.
			return false
		}

		// What is put into an object of a known type can only be a step of that object.
		return (step.into != nil || !analyzer.memberIndex().reachesLibrary(step)) &&
			!slices.ContainsFunc(functions, func(iterator memberFunction) bool {
				return analyzer.canGive(iterator, step)
			})
	})

	return append(functions, steps...)
}

// canGive reports whether an iterator function of the project can return the object
// that a step nobody knows belongs to.
func (analyzer *Analyzer) canGive(iterator, step memberFunction) bool {
	object := step.into
	if step.owner != nil {
		object = analyzer.typeOfOwner(step.owner)
	}

	if object == nil || iterator.declaration == nil {
		return true
	}

	signature := analyzer.checker.GetSignatureFromDeclaration(iterator.declaration)

	return signature == nil || analyzer.canBeUnderType(object,
		shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
}

// iterationFunctions are the functions that iterating a value can run. What a
// generator of the project returns is an object of the library.
func (analyzer *Analyzer) iterationFunctions(value *shimast.Node) []memberFunction {
	current := analyzer.checker.GetTypeAtLocation(value)

	functions := analyzer.iterationMembers(current)
	if !analyzer.isGeneratorCall(value) {
		return functions
	}

	return slices.DeleteFunc(functions, func(member memberFunction) bool {
		return analyzer.placeInArray(member) == inNoObject
	})
}

func (analyzer *Analyzer) isGeneratorCall(value *shimast.Node) bool {
	call := skipOuter(value)
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	function := analyzer.functionValue(call.Expression())

	return function != nil && isGenerator(function)
}

func (analyzer *Analyzer) settlingFunctions(value *shimast.Node) []memberFunction {
	return analyzer.implicitMembers(analyzer.checker.GetTypeAtLocation(value), calledMember, thenName)
}

// disposalEffects are the effects of what runs at the end of the block of a using declaration. The
// functions under a name are joined once for all blocks.
func (analyzer *Analyzer) disposalEffects(value *shimast.Node) []*functionEffects {
	current := analyzer.checker.GetTypeAtLocation(value)
	if !analyzer.isReferenceType(current) {
		return nil
	}

	return analyzer.effectsUnder(current, disposingNames())
}

// effectsUnder are the effects of the functions of the project that can run under some names of a value
// of a type. Those under one name are joined once, and not again for every value.
func (analyzer *Analyzer) effectsUnder(current *shimchecker.Type, names []string) []*functionEffects {
	var effects []*functionEffects

	for _, name := range names {
		if key := (memberKey{name: name, kind: calledMember}); analyzer.hasMember(key) {
			effects = append(effects, analyzer.effectsOfMember(key, nil, current, nil, nil))
		}
	}

	return effects
}

// disturbedByDisposal is what the end of a block runs for the value of a using declaration, which
// stands under a name or in a pattern of a loop. A value that is no object, null or undefined, runs
// nothing.
func (analyzer *Analyzer) disturbedByDisposal(value *shimast.Node) disturbance {
	ran := analyzer.disposalEffects(value)
	if analyzer.hidesRunner(value, disposingNames()) ||
		len(ran) == settings.EmptyLength && analyzer.isReference(value) {
		return anyDisturbance()
	}

	result := noDisturbance()

	for _, effects := range ran {
		result = result.joined(&effects.disturbed)
	}

	// The end of a block closes the iterator of a generator, and any other one by its return.
	receiver := analyzer.checker.GetTypeAtLocation(value)
	if analyzer.fitsGenerator(receiver) {
		generated := analyzer.disturbedByGenerators()
		result = result.joined(&generated)
	}

	if analyzer.closesOwnIterator(receiver) {
		closed := analyzer.disturbedByLibrary([]*shimast.Node{value}, nextMember)
		result = result.joined(&closed)
	}

	return result
}

// accessorFunctions are the accessors behind a member of a value, or behind
// any member when its name is not known.
func (analyzer *Analyzer) accessorFunctions(access *shimast.Node, kind memberKind) []memberFunction {
	current := analyzer.checker.GetTypeAtLocation(access.Expression())
	if name, known := analyzer.accessedName(access); known {
		return analyzer.implicitMembers(current, kind, name)
	}

	return analyzer.everyAccessor(current, kind)
}

// hasAccessors reports whether a value of a type can be an object with
// accessors of the project. An array has none.
func (analyzer *Analyzer) hasAccessors(current *shimchecker.Type) bool {
	return analyzer.isReferenceType(current) && (current == nil || !analyzer.isArrayLike(current))
}

// everyAccessor are all accessors an object of a type can have.
func (analyzer *Analyzer) everyAccessor(current *shimchecker.Type, kind memberKind) []memberFunction {
	if !analyzer.hasAccessors(current) {
		return nil
	}

	var functions []memberFunction

	for _, member := range analyzer.memberIndex().kinds[kind] {
		if !member.given {
			functions = append(functions, member)
		}
	}

	return functions
}

// copiedAccessors are the getters that copying the fields of an object of a
// type runs. Every type gets the same list, so nobody may change it.
func (analyzer *Analyzer) copiedAccessors(current *shimchecker.Type) []memberFunction {
	if !analyzer.hasAccessors(current) {
		return nil
	}

	return analyzer.memberIndex().copied()
}

// collectCopiedGetters finds the getters that copying the fields of an object runs: a
// spread, a rest element, Object.assign, Object.entries, Object.values and
// JSON.stringify read only the own members that are enumerable (ECMAScript,
// CopyDataProperties, EnumerableOwnProperties). An accessor of a class is
// neither of the two, unless its property descriptor was read.
func (analyzer *Analyzer) collectCopiedGetters() []memberFunction {
	index := analyzer.memberIndex()
	described := slices.DeleteFunc(slices.Collect(maps.Keys(index.taken)),
		func(taken takenMember) bool { return !taken.described })

	return slices.Clip(slices.DeleteFunc(slices.Clone(index.kinds[getterMember]), func(member memberFunction) bool {
		return member.given || member.declaration != nil && !member.trap && isAccessorKind(member.declaration.Kind) &&
			isClass(member.declaration.Parent) && !analyzer.isTakenByAny(member.declaration, described)
	}))
}

// isTakenByAny reports whether one of the members read as a value can be an
// accessor.
func (analyzer *Analyzer) isTakenByAny(accessor *shimast.Node, members []takenMember) bool {
	return slices.ContainsFunc(members, func(taken takenMember) bool { return analyzer.isTakenBy(accessor, taken) })
}

// patternMembers are the functions that reading a value into a pattern runs:
// the iterator for an array pattern and the patterns in it, the getters of the names for an
// object pattern. What a pattern inside it reads is a part of the value.
func (analyzer *Analyzer) patternMembers(pattern *shimast.Node) []memberFunction {
	current := analyzer.checker.GetTypeAtLocation(pattern)

	var functions []memberFunction

	switch pattern.Kind {
	case shimast.KindArrayBindingPattern, shimast.KindArrayLiteralExpression:
		return append(analyzer.iterationMembers(current), analyzer.elementPatterns(pattern)...)
	case shimast.KindObjectLiteralExpression:
		for _, property := range pattern.AsObjectLiteralExpression().Properties.Nodes {
			functions = append(functions, analyzer.targetMembers(current, property)...)
		}
	case shimast.KindObjectBindingPattern:
		for _, element := range pattern.Elements() {
			functions = append(functions, analyzer.elementMembers(current, element)...)
		}
	default:
	}

	return functions
}

// elementPatterns are the functions that the patterns in the elements of an array pattern run.
func (analyzer *Analyzer) elementPatterns(pattern *shimast.Node) []memberFunction {
	var functions []memberFunction

	for _, element := range pattern.Elements() {
		switch {
		case pattern.Kind == shimast.KindArrayLiteralExpression:
			functions = append(functions, analyzer.targetPattern(spreadOr(element))...)
		case element.Name() != nil:
			functions = append(functions, analyzer.patternMembers(element.Name())...)
		default:
		}
	}

	return functions
}

// elementMembers are the functions that an element of an object pattern runs.
func (analyzer *Analyzer) elementMembers(current *shimchecker.Type, element *shimast.Node) []memberFunction {
	functions := analyzer.readMembers(
		current, analyzer.nameOfElement(element), element.AsBindingElement().DotDotDotToken != nil)
	if element.Name() == nil {
		return functions
	}

	return append(functions, analyzer.patternMembers(element.Name())...)
}

// targetMembers are the functions that a property of an assignment pattern
// runs.
func (analyzer *Analyzer) targetMembers(current *shimchecker.Type, property *shimast.Node) []memberFunction {
	functions := analyzer.readMembers(
		current, analyzer.nameOfTarget(property), property.Kind == shimast.KindSpreadAssignment)
	if property.Kind != shimast.KindPropertyAssignment {
		return functions
	}

	return append(functions, analyzer.targetPattern(property.Initializer())...)
}

// targetPattern are the functions that a target of an assignment pattern runs
// when it is a pattern itself, with or without a default value.
func (analyzer *Analyzer) targetPattern(target *shimast.Node) []memberFunction {
	target = skipOuter(target)
	if target.Kind == shimast.KindBinaryExpression {
		target = skipOuter(target.AsBinaryExpression().Left)
	}

	return analyzer.patternMembers(target)
}

// readMembers are the getters that reading a member with a name runs, any when
// the name is not known, or those that a rest element runs.
func (analyzer *Analyzer) readMembers(current *shimchecker.Type, name string, rest bool) []memberFunction {
	switch {
	case rest:
		return analyzer.copiedAccessors(current)
	case name == anyName:
		return analyzer.everyAccessor(current, getterMember)
	default:
		return analyzer.implicitMembers(current, getterMember, name)
	}
}

// nameOfElement is the name of the member that an element of an object pattern
// reads, or anyName.
func (analyzer *Analyzer) nameOfElement(element *shimast.Node) string {
	name, known := analyzer.nameWritten(eitherNode(element.PropertyName(), element.Name()))
	if !known || element.AsBindingElement().DotDotDotToken != nil {
		return anyName
	}

	return name
}

// effectsBehindAll are the effects of functions that members can run.
func (analyzer *Analyzer) effectsBehindAll(functions []memberFunction) []*functionEffects {
	effects := make([]*functionEffects, settings.EmptyLength, len(functions))
	for _, member := range functions {
		effects = append(effects, analyzer.effectsBehind(member))
	}

	return effects
}

// implicitEffect is what functions that run without a call do with the object
// they belong to.
func implicitEffect(ran []*functionEffects) parameterEffect {
	result := noEffect()

	for _, effects := range ran {
		result = result.joined(effects.receiver)
	}

	return result
}

// leavesParts reports whether a spread value still holds an object in a
// literal: a property written after it takes the place of the one it has.
func (analyzer *Analyzer) leavesParts(spread *shimast.Node, after []*shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(spread.Expression())
	if spread.Kind != shimast.KindSpreadAssignment || current == nil ||
		current.Flags()&shimchecker.TypeFlagsObject == noFlags || analyzer.isArrayLike(current) {
		return analyzer.holdsParts(spread.Expression())
	}

	replaced := map[string]bool{}

	for _, property := range after {
		if name, known := analyzer.nameOfReplacement(property); known {
			replaced[name] = true
		}
	}

	if len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) > settings.EmptyLength {
		return analyzer.holdsParts(spread.Expression())
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
		func(property *shimast.Symbol) bool {
			return !replaced[property.Name()] &&
				analyzer.carriesObjects(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}

func (analyzer *Analyzer) nameOfReplacement(property *shimast.Node) (string, bool) {
	if property.Kind != shimast.KindPropertyAssignment && property.Kind != shimast.KindShorthandPropertyAssignment {
		return anyName, false
	}

	return analyzer.nameWritten(property.Name())
}
