package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// memberReaders are the functions of the library that give the members of an
// object as values, by what they can give.
func memberReaders() map[string]takenMember {
	enumerable := takenMember{name: anyName, described: false, enumerable: true}
	described := takenMember{name: anyName, described: true, enumerable: false}

	return map[string]takenMember{
		valuesMethod: enumerable, entriesMethod: enumerable,
		"getOwnPropertyDescriptor": described, "getOwnPropertyDescriptors": described,
		readingTrap: {name: anyName, described: false, enumerable: false},
	}
}

// takenMember is a member that is read as a value: a method taken from its
// object can be called on another one.
type takenMember struct {
	// name is anyName when it is not known which member is read.
	name string
	// described is set when a property descriptor gives the function, also that
	// of an accessor.
	described bool
	// enumerable is set when only the members that a loop over the object finds
	// are read: a method of a class is none (ECMAScript, MethodDefinitionEvaluation).
	enumerable bool
}

// collectThisUser records a function of the project that names its this: where
// it is a value, the object it is called on is any object that has it.
func (analyzer *Analyzer) collectThisUser(keyword *shimast.Node) {
	index := analyzer.effects.members
	owner := thisOwner(keyword)

	if owner == nil || !shimast.IsFunctionLike(owner) || owner.Kind == shimast.KindConstructor {
		return
	}

	if !index.namesThis[owner] {
		index.namesThis[owner] = true
		index.thisUsers = append(index.thisUsers, owner)
	}
}

// collectTakenMember records a member that is read as a value, and a function of
// the library that reads members, wherever it is named.
func (analyzer *Analyzer) collectTakenMember(access *shimast.Node) {
	name, known := analyzer.accessedName(access)
	if !known {
		name = anyName
	}

	placed, call := outerParent(access), callOf(access)
	if call == nil || !analyzer.isForwarded(call) {
		analyzer.collectMemberReader(access.Expression(), name, analyzer.nameAsked(call))
	}

	switch {
	case call != nil:
	case isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child:
	case analyzer.canTypeBeCalled(analyzer.checker.GetTypeAtLocation(access)):
		analyzer.take(name)
	default:
	}
}

// nameAsked is the name in the second argument of a call, which is the member
// that Reflect.get and Object.getOwnPropertyDescriptor read, or anyName when
// it does not show it.
func (analyzer *Analyzer) nameAsked(call *shimast.Node) string {
	if call == nil {
		return anyName
	}

	arguments := argumentsOf(call)
	if len(arguments) <= singleArgument || slices.ContainsFunc(arguments, isSpread) {
		return anyName
	}

	if name, known := analyzer.nameOfKey(arguments[singleArgument]); known {
		return name
	}

	return anyName
}

// collectMemberReader records what a function of Object or Reflect with a name
// gives, when it is asked for one member or for any.
func (analyzer *Analyzer) collectMemberReader(object *shimast.Node, name, asked string) {
	current := analyzer.checker.GetTypeAtLocation(object)
	if current == nil {
		return
	}

	readsMembers := current.Flags()&shimchecker.TypeFlagsAny != noFlags || current.Symbol() != nil &&
		slices.Contains([]string{objectConstructor, reflectNamespace}, current.Symbol().Name())
	if !readsMembers {
		return
	}

	if taken, found := memberReaders()[name]; found {
		taken.name = asked
		analyzer.effects.members.taken[taken] = true
	}
}

func (analyzer *Analyzer) take(name string) {
	analyzer.effects.members.taken[takenMember{name: name, described: false, enumerable: false}] = true
}

// collectTakenByPattern does the same for the members that an object pattern
// reads: of a declaration, a parameter, an assignment or a loop.
func (analyzer *Analyzer) collectTakenByPattern(pattern *shimast.Node) {
	switch {
	case pattern.Kind == shimast.KindObjectBindingPattern:
		for _, element := range pattern.Elements() {
			analyzer.takeByPattern(pattern, analyzer.nameOfElement(element))
		}
	case isAssignedPattern(pattern), inAssignmentPattern(pattern):
		for _, property := range pattern.AsObjectLiteralExpression().Properties.Nodes {
			analyzer.takeByPattern(pattern, analyzer.nameOfTarget(property))
		}
	default:
	}
}

// nameOfTarget is the name of the member that a property of an assignment
// pattern reads.
func (analyzer *Analyzer) nameOfTarget(property *shimast.Node) string {
	if name, known := analyzer.nameOfReplacement(property); known {
		return name
	}

	return anyName
}

func (analyzer *Analyzer) takeByPattern(pattern *shimast.Node, name string) {
	analyzer.collectMemberReader(pattern, name, anyName)
	analyzer.take(name)
}

// isDetached reports whether a function that names its this can be called on an
// object it was not written for.
func (analyzer *Analyzer) isDetached(function *shimast.Node) bool {
	index := analyzer.memberIndex()
	if known, found := index.detached[function]; found {
		return known
	}

	detached := !isAccessorKind(function.Kind) && function.Kind != shimast.KindMethodDeclaration
	for taken := range index.taken {
		detached = detached || analyzer.isTakenBy(function, taken)
	}

	index.detached[function] = detached

	return detached
}

func isAccessorKind(kind shimast.Kind) bool {
	return kind == shimast.KindGetAccessor || kind == shimast.KindSetAccessor
}

// isTakenBy reports whether a member read as a value can be a method or an
// accessor of the project. Only the names are compared: a type is no proof
// (named).
func (analyzer *Analyzer) isTakenBy(function *shimast.Node, taken takenMember) bool {
	name, known := analyzer.nameWrittenIn(function)

	return (taken.described || !isAccessorKind(function.Kind)) && (!taken.enumerable || !isClass(function.Parent)) &&
		(taken.name == anyName || !known || taken.name == name)
}

// detachedReceiver is what a function nobody knows can do with the object that
// it is called on. It gets that object as its this only, and every function of
// the project that names its this is known: so it does what one of those does
// that can be called on another object. The types of the two say nothing: an
// object can have more than its type shows.
func (analyzer *Analyzer) detachedReceiver() parameterEffect {
	asked := joinedKey{
		member:   memberKey{name: anyName, kind: detachedMember},
		resolved: nil, foreign: nil, holder: nil, apart: false, byName: true, elsewhere: false, ofArray: false,
	}

	return analyzer.effects.joinedOnce(asked, func() *functionEffects {
		result := noEffects(nil)

		for _, user := range analyzer.memberIndex().thisUsers {
			if analyzer.isDetached(user) {
				receiver := analyzer.effectsOf(user).receiver
				// There can be thousands of types, so detachedOwners reads them where they are asked for.
				receiver.through = nil
				result.receiver = result.receiver.joined(receiver)
			}
		}

		return result
	}).receiver
}

// unknownEffects are the effects of a member that runs a function nobody knows.
// Every such member gets the same ones, so nobody may change them: a program
// asks for them at each of its calls.
func (analyzer *Analyzer) unknownEffects() *functionEffects {
	detached := analyzer.detachedReceiver()
	if known := analyzer.effects.unknown; known != nil && analyzer.effects.detached == detached {
		return known
	}

	effects := anyEffects()
	effects.receiver = effects.receiver.joined(detached)
	effects.receiver.through = &receiverTypes{owners: nil, unknown: false, strange: true}
	effects.further.guessed = true
	analyzer.effects.unknown, analyzer.effects.detached = effects, detached

	return effects
}

// includeForeign adds what the members of objects do that no class of the
// project made. One that is not found is a method of a declared type, so the
// types of its parameters say what it writes.
func (analyzer *Analyzer) includeForeign(result *functionEffects, foreign []memberFunction) {
	for _, member := range foreign {
		effects := analyzer.effectsBehind(member)
		if member.declaration == nil {
			declared := *effects
			declared.further.guessed = false
			effects = &declared
		}

		result.include(effects)
	}
}

// effectsBehind are the effects of a function that a member can run.
func (analyzer *Analyzer) effectsBehind(member memberFunction) *functionEffects {
	switch {
	case member.trap:
		return analyzer.trapEffects(member.declaration)
	case member.declaration != nil:
		return analyzer.effectsOf(member.declaration)
	default:
		return analyzer.unknownEffects()
	}
}
