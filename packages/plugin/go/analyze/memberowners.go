package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// fittingKey is a member of a value of a type.
type fittingKey struct {
	receiver *shimchecker.Type
	member   memberKey
}

// fitting are the functions of the project that a member of a value of a type
// can run. TypeScript compares types by their structure, so every object that
// has what the type requires can be behind it: an object of another class, a
// literal, one whose member was replaced. A function whose owner is not known
// can be behind every type.
func (analyzer *Analyzer) fitting(key memberKey, receiver *shimchecker.Type) []memberFunction {
	index := analyzer.memberIndex()
	asked := fittingKey{receiver: receiver, member: key}

	if known, found := index.fitting[asked]; found {
		return known
	}

	functions := analyzer.membersThatFit(key, receiver)
	index.fitting[asked] = functions

	return functions
}

func (analyzer *Analyzer) membersThatFit(key memberKey, receiver *shimchecker.Type) []memberFunction {
	index := analyzer.memberIndex()
	// An array has an accessor only where the project defines one for it.
	ofArray := key.kind != calledMember && receiver != nil && analyzer.isArrayLike(receiver)

	named := slices.Concat(index.functions[key], index.functions[memberKey{name: anyName, kind: key.kind}])

	// The result is remembered, so it must not hold the memory of all that is
	// named the same.
	var fitting []memberFunction

	for _, member := range named {
		if !member.given && (!ofArray || index.standsInArray(member)) && analyzer.fits(member.owner, receiver) {
			fitting = append(fitting, member)
		}
	}

	return fitting
}

// standsInArray reports whether an accessor of the project can belong to an
// array.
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

	if receiver.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return slices.ContainsFunc(receiver.Types(), func(member *shimchecker.Type) bool {
			return analyzer.isReferenceType(member) && analyzer.fits(owner, member)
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

	return found != nil &&
		(declaration == nil || !isHiddenMember(declaration) || found.ValueDeclaration() == declaration)
}

// isHiddenMember reports whether a member is private or protected.
func isHiddenMember(declaration *shimast.Node) bool {
	return declaration.ModifierFlags()&(shimast.ModifierFlagsPrivate|shimast.ModifierFlagsProtected) != noFlags ||
		declaration.Name() != nil && declaration.Name().Kind == shimast.KindPrivateIdentifier
}

// ownerOf is the type of the objects a member of a class or an object literal
// belongs to, or nil when it is not known.
func (analyzer *Analyzer) ownerOf(member *shimast.Node) *shimchecker.Type {
	owner := member.Parent

	switch {
	case owner.Kind == shimast.KindObjectLiteralExpression:
		if expected := analyzer.checker.GetContextualType(owner, noFlags); expected != nil &&
			expected.Flags()&shimchecker.TypeFlagsAny != noFlags {
			return nil
		}

		return analyzer.checker.GetTypeAtLocation(owner)
	case owner.Symbol() == nil:
		return nil
	case isStatic(member):
		return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, owner.Symbol())
	default:
		return shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, owner.Symbol())
	}
}

// collectLoose records the objects whose members another object can get, and
// those an assertion gives a type they do not have.
func (analyzer *Analyzer) collectLoose(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindSpreadAssignment:
		analyzer.loosen(analyzer.checker.GetTypeAtLocation(node.Expression()))
	case shimast.KindCallExpression:
		if writerName(calleeOf(node)) != assignMethod || !analyzer.declaredInStandardLibrary(node) {
			return
		}

		for _, source := range node.Arguments()[min(singleArgument, len(node.Arguments())):] {
			analyzer.loosen(analyzer.checker.GetTypeAtLocation(source))
		}
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		analyzer.collectAsserted(node)
	default:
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
	}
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
		functions = append(functions, analyzer.fitting(memberKey{name: name, kind: kind}, current)...)
	}

	return functions
}

func (analyzer *Analyzer) conversionFunctions(value *shimast.Node) []memberFunction {
	return analyzer.implicitMembers(analyzer.checker.GetTypeAtLocation(value), calledMember, conversionNames()...)
}

func iterationMethods() []string { return append(iteratorNames(), nextNames()...) }

func (analyzer *Analyzer) iterationFunctions(value *shimast.Node) []memberFunction {
	return analyzer.implicitMembers(analyzer.checker.GetTypeAtLocation(value), calledMember, iterationMethods()...)
}

func (analyzer *Analyzer) settlingFunctions(value *shimast.Node) []memberFunction {
	return analyzer.implicitMembers(analyzer.checker.GetTypeAtLocation(value), calledMember, thenName)
}

// disposingFunctions run at the end of the block of a using declaration.
func (analyzer *Analyzer) disposingFunctions(value *shimast.Node) []memberFunction {
	return analyzer.implicitMembers(analyzer.checker.GetTypeAtLocation(value), calledMember,
		symbolNameSign+"dispose", symbolNameSign+"asyncDispose")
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

// everyAccessor are all accessors an object of a type can have.
func (analyzer *Analyzer) everyAccessor(current *shimchecker.Type, kind memberKind) []memberFunction {
	if !analyzer.isReferenceType(current) || current != nil && analyzer.isArrayLike(current) {
		return nil
	}

	var functions []memberFunction

	for _, member := range analyzer.memberIndex().kinds[kind] {
		if !member.given && analyzer.fits(member.owner, current) {
			functions = append(functions, member)
		}
	}

	return functions
}

// patternMembers are the functions that reading a value into a pattern runs:
// the iterator for an array pattern, the getters of the names for an object
// pattern. What a pattern inside it reads is a part of the value.
func (analyzer *Analyzer) patternMembers(pattern *shimast.Node) []memberFunction {
	current := analyzer.checker.GetTypeAtLocation(pattern)

	switch pattern.Kind {
	case shimast.KindArrayBindingPattern, shimast.KindArrayLiteralExpression:
		return analyzer.implicitMembers(current, calledMember, iterationMethods()...)
	case shimast.KindObjectLiteralExpression:
		return analyzer.everyAccessor(current, getterMember)
	case shimast.KindObjectBindingPattern:
	default:
		return nil
	}

	var functions []memberFunction

	for _, element := range pattern.Elements() {
		if name := analyzer.nameOfElement(element); name == anyName {
			functions = append(functions, analyzer.everyAccessor(current, getterMember)...)
		} else {
			functions = append(functions, analyzer.implicitMembers(current, getterMember, name)...)
		}

		if element.Name() != nil {
			functions = append(functions, analyzer.patternMembers(element.Name())...)
		}
	}

	return functions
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

// implicitEffect is what functions that run without a call do with the object
// they belong to.
func (analyzer *Analyzer) implicitEffect(functions []memberFunction) parameterEffect {
	result := noEffect()

	for _, member := range functions {
		result = result.joined(analyzer.effectsBehind(member).receiver)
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
