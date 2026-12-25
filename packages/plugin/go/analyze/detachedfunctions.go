package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// descriptorReaders give the functions behind the members of an object as
// values.
func descriptorReaders() []string {
	return []string{"getOwnPropertyDescriptor", "getOwnPropertyDescriptors"}
}

// takenMember is a member that is read as a value: a method taken from its
// object can be called on another one.
type takenMember struct {
	owner *shimchecker.Type
	// name is anyName when it is not known which member is read.
	name string
	// described is set when a property descriptor gives the function, also that
	// of an accessor.
	described bool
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

// collectTakenMember records a member that is read as a value.
func (analyzer *Analyzer) collectTakenMember(access *shimast.Node) {
	owner := analyzer.checker.GetTypeAtLocation(access.Expression())

	name, known := analyzer.accessedName(access)
	if !known {
		name = anyName
	}

	placed, call := outerParent(access), callOf(access)

	switch {
	case call != nil:
		if arguments := argumentsOf(call); slices.Contains(descriptorReaders(), name) &&
			len(arguments) > settings.EmptyLength {
			described := analyzer.checker.GetTypeAtLocation(arguments[settings.FirstElement])
			analyzer.effects.members.taken[takenMember{name: anyName, owner: described, described: true}] = true
		}
	case isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child:
	case analyzer.canTypeBeCalled(analyzer.checker.GetTypeAtLocation(access)):
		analyzer.effects.members.taken[takenMember{name: name, owner: owner, described: false}] = true
	default:
	}
}

// collectTakenByPattern does the same for the members an object pattern reads.
func (analyzer *Analyzer) collectTakenByPattern(pattern *shimast.Node) {
	owner := analyzer.checker.GetTypeAtLocation(pattern)

	for _, element := range pattern.Elements() {
		taken := takenMember{name: analyzer.nameOfElement(element), owner: owner, described: false}
		analyzer.effects.members.taken[taken] = true
	}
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
// accessor of the project.
func (analyzer *Analyzer) isTakenBy(function *shimast.Node, taken takenMember) bool {
	name, known := analyzer.nameWrittenIn(function)

	return (taken.described || !isAccessorKind(function.Kind)) &&
		(taken.name == anyName || !known || taken.name == name) &&
		analyzer.fits(analyzer.ownerOf(function), taken.owner)
}

// detachedReceiver is what a function nobody knows can do with the object that
// it is called on. It gets that object as its this only, and every function of
// the project that names its this is known: so it does what one of those does
// that can be called on another object. The types of the two say nothing: an
// object can have more than its type shows.
func (analyzer *Analyzer) detachedReceiver() parameterEffect {
	asked := joinedKey{
		member: memberKey{name: anyName, kind: detachedMember}, resolved: nil, receiver: nil, byName: true,
	}

	return analyzer.effects.joinedOnce(asked, func() *functionEffects {
		result := noEffects(nil)

		for _, user := range analyzer.memberIndex().thisUsers {
			if analyzer.isDetached(user) {
				result.receiver = result.receiver.joined(analyzer.effectsOf(user).receiver)
			}
		}

		return result
	}).receiver
}

// unknownEffects are the effects of a member that runs a function nobody knows.
func (analyzer *Analyzer) unknownEffects() *functionEffects {
	effects := anyEffects()
	effects.receiver = effects.receiver.joined(analyzer.detachedReceiver())

	return effects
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
