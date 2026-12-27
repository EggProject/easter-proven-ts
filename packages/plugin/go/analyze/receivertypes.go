package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// receiverTypes are the types through which a method changes its receiver. A parameter
// states its type, and a body has to keep its conditions, but the receiver of a method has
// the type of the class that the method is written in, which can lack a condition of the
// class that inherits it.
type receiverTypes struct {
	// owners are the declarations of the types. The nodes are compared, because each walk
	// over a body makes some of the types anew. Methods of one name are joined again and
	// again, so the sets share what they have in common. Nil is an empty set.
	owners *sharedMap[*shimast.Node, bool]
	// unknown is set when a type is not known.
	unknown bool
	// strange is set when a function that nobody can name can change the receiver: the
	// functions that can stand there decide (canStrangerBreak, detachedOwners).
	strange bool
}

// changeOwners has the change through the type of each declaration once, so that equal sets
// share their parts.
type changeOwners struct {
	none   *sharedMap[*shimast.Node, bool]
	single map[*shimast.Node]*receiverTypes
}

func newChangeOwners() *changeOwners {
	return &changeOwners{none: newSharedMap[*shimast.Node, bool](), single: map[*shimast.Node]*receiverTypes{}}
}

// of is a change through the type of one declaration, or nil when it is not known.
func (owners *changeOwners) of(owner *shimast.Node) *receiverTypes {
	if owner == nil {
		return unknownOwner()
	}

	known, found := owners.single[owner]
	if !found {
		known = &receiverTypes{owners: owners.none.copied(), unknown: false, strange: false}
		known.owners.set(owner, true)
		owners.single[owner] = known
	}

	return known
}

// unknownOwner is a change through a type that is not known.
func unknownOwner() *receiverTypes { return &receiverTypes{owners: nil, unknown: true, strange: false} }

// joined are the types of a call that can run either method. A nil set has none.
func (types *receiverTypes) joined(other *receiverTypes) *receiverTypes {
	if types == nil || other == nil || types == other {
		return cmp.Or(types, other)
	}

	result := &receiverTypes{
		owners: joinedOwners(types.owners, other.owners), unknown: types.unknown || other.unknown,
		strange: types.strange || other.strange,
	}

	switch *result {
	case *types:
		return types
	case *other:
		return other
	default:
		return result
	}
}

// joinedOwners is one of the two sets when it has all of the other one, or a new one.
func joinedOwners(first, second *sharedMap[*shimast.Node, bool]) *sharedMap[*shimast.Node, bool] {
	if first == nil || second == nil || first == second {
		return cmp.Or(first, second)
	}

	larger := first
	if first.length < second.length {
		larger = second
	}

	if union := unionOf(first, second); union.length > larger.length {
		return union
	}

	return larger
}

// sameTypes is the first set when both have the same types, or nil.
func sameTypes(first, second *receiverTypes) *receiverTypes {
	if first == nil || second == nil || first.strange != second.strange || first.unknown != second.unknown ||
		!haveSameOwners(first.owners, second.owners) {
		return nil
	}

	return first
}

func haveSameOwners(first, second *sharedMap[*shimast.Node, bool]) bool {
	if first == nil || second == nil || first == second {
		return first == second
	}

	return first.length == second.length && !addMissing(first.copied(), second)
}

// inOrder are the declarations in one order, so that a message names the same place in
// every run, with the unknown one first.
func (types *receiverTypes) inOrder() []*shimast.Node {
	var ordered []*shimast.Node

	if types.owners != nil {
		for owner := range types.owners.entries() {
			ordered = append(ordered, owner)
		}
	}

	slices.SortFunc(ordered, comparePlaces)

	if types.unknown {
		return append([]*shimast.Node{nil}, ordered...)
	}

	return ordered
}

// changedThrough records in a summary the types of a change of the receiver.
func (walker *ownershipWalker) changedThrough(holders []*holder, types *receiverTypes) {
	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil && current.position == receiverPosition {
			effect.through = effect.through.joined(types)
		}
	}
}

// changedAs is changedThrough for a change through one type, or nil when it is not known. A
// type that keeps the conditions of the receiver counts as the type of the receiver.
func (walker *ownershipWalker) changedAs(holders []*holder, declared *shape) {
	if walker.summary == nil || !slices.Contains(holders, walker.receiver) {
		return
	}

	owner := walker.function.Parent
	if own := walker.analyzer.memberOwnerType(owner); own == nil ||
		!walker.analyzer.keepsConditionsOf(own, declared, own) {
		owner = nil
		if declared != nil {
			owner = declared.declaration
		}
	}

	walker.changedThrough([]*holder{walker.receiver}, walker.analyzer.changeOwners.of(owner))
}

// changeOf records in a summary how a callee changes its argument through a type.
func (walker *ownershipWalker) changeOf(lent *lentArgument, declared *shape) {
	if lent.isPlainReceiver() {
		walker.changedThrough(lent.holders, lent.effect.through)
	} else {
		walker.changedAs(lent.holders, declared)
	}
}

// isPlainReceiver reports whether an argument is the receiver of a method that does not
// state its type.
func (lent *lentArgument) isPlainReceiver() bool {
	return lent.parameter == thisKeyword && lent.declared == nil && !lent.effect.loosened
}

// changeType is the type through which a callee changes an argument, or nil when it is not
// known. TypeScript lets a method with a weaker parameter take the place of another one, and
// a change through such a parameter counts as one through a type that is not known.
func (walker *ownershipWalker) changeType(lent *lentArgument) *shape {
	declared := lent.placed()
	if declared == nil || lent.place == nil || !walker.asksChangeType(lent.holders) ||
		!walker.changesUnderOther(lent) {
		return declared
	}

	return nil
}

// asksChangeType reports whether the type of a change of a value decides something.
func (walker *ownershipWalker) asksChangeType(holders []*holder) bool {
	if walker.summary != nil {
		return slices.Contains(holders, walker.receiver)
	}

	return len(walker.pending) > settings.EmptyLength || walker.isLent(holders)
}

// isLent reports whether a function that nobody can name can still hold a value.
func (walker *ownershipWalker) isLent(holders []*holder) bool {
	return slices.ContainsFunc(holders, func(current *holder) bool {
		return slices.ContainsFunc(walker.state.placed.at(current).elements, func(place placedValue) bool {
			return place.lent
		})
	})
}

// changesUnderOther is changesUnderWeakerType for the methods that the type of the receiver
// allows. Any other method of the same name is one that nobody can name. In a summary it
// counts without a question: the effects that answer it are not final there.
func (walker *ownershipWalker) changesUnderOther(lent *lentArgument) bool {
	analyzer, callee := walker.analyzer, calleeOf(lent.place.call)
	if !isMemberAccess(callee) {
		return false
	}

	name, known := analyzer.accessedName(callee)

	return known && slices.ContainsFunc(analyzer.calledUnder(name, callee), func(member memberFunction) bool {
		return member.declaration != nil && analyzer.isWeakerChange(lent.place, member.declaration) &&
			(walker.summary != nil ||
				!analyzer.isRefusedAs(member, analyzer.checker.GetTypeAtLocation(callee.Expression())) ||
				slices.ContainsFunc(lent.holders, func(current *holder) bool {
					return analyzer.canStrangerBreak(current.shownType())
				}))
	})
}

// breaksLentThrough is breaksLent for a callee that changes an argument through a type.
func (walker *ownershipWalker) breaksLentThrough(node *shimast.Node, lent *lentArgument, declared *shape) {
	if !lent.isPlainReceiver() {
		walker.breaksLent(node, lent.holders, declared)
	}

	types := lent.effect.through
	if lent.parameter != thisKeyword || types == nil || walker.summary != nil || !walker.isLent(lent.holders) {
		return
	}

	for _, owner := range types.inOrder() {
		walker.breaksLent(node, lent.holders, walker.analyzer.memberOwnerType(owner))
	}

	if types.strange {
		walker.breaksLentStrangely(node, lent.holders)
	}
}

// breaksLentStrangely is breaksLent for a method that nobody can name.
func (walker *ownershipWalker) breaksLentStrangely(node *shimast.Node, holders []*holder) {
	for _, owner := range walker.analyzer.detachedOwners().inOrder() {
		walker.breaksLent(node, holders, walker.analyzer.memberOwnerType(owner))
	}

	walker.breaksLent(node, slices.DeleteFunc(slices.Clone(holders), func(current *holder) bool {
		return !walker.analyzer.canStrangerBreak(current.shownType())
	}), nil)
}

// detachedOwners are the types through which the methods change their receiver that the
// project reads as values, so that they can run on every object. Only a walk that is no
// summary asks for them: by then the effects of these methods are final.
func (analyzer *Analyzer) detachedOwners() *receiverTypes {
	if analyzer.detachedReceivers != nil {
		return analyzer.detachedReceivers
	}

	types := &receiverTypes{owners: nil, unknown: false, strange: false}

	for _, user := range analyzer.memberIndex().thisUsers {
		if through := analyzer.effectsOf(user).receiver.through; analyzer.isDetached(user) && through != nil {
			types.owners = joinedOwners(types.owners, through.owners)
			types.unknown = types.unknown || through.unknown
		}
	}

	analyzer.detachedReceivers = types

	return types
}

// memberOwnerType is the type that this has in the members of a class, an interface, a type
// literal or an object literal, or nil. An object literal has the type that its place asks for.
func (analyzer *Analyzer) memberOwnerType(owner *shimast.Node) *shape {
	if owner == nil {
		return nil
	}

	if owner.Kind == shimast.KindObjectLiteralExpression {
		owner = analyzer.askedType(owner)
	}

	switch {
	case owner == nil:
		return nil
	case isClass(owner):
		return analyzer.classShape(owner)
	case owner.Kind == shimast.KindTypeLiteral:
		return analyzer.shapeOf(owner)
	case owner.Kind == shimast.KindInterfaceDeclaration:
		return analyzer.interfaceShape(owner)
	default:
		return nil
	}
}

// askedType is the declaration of the type that the place of an object literal asks for, or nil.
func (analyzer *Analyzer) askedType(literal *shimast.Node) *shimast.Node {
	expected := analyzer.checker.GetContextualType(literal, noFlags)
	if expected == nil {
		return nil
	}

	made := analyzer.checker.GetTypeAtLocation(literal)
	// Of Item | undefined the literal is an Item.
	possible := slices.DeleteFunc(slices.Clone(membersOfUnion(expected)), func(member *shimchecker.Type) bool {
		return !analyzer.checker.IsTypeAssignableTo(made, member)
	})

	if len(possible) != singleArgument || possible[settings.FirstElement].Symbol() == nil ||
		len(possible[settings.FirstElement].Symbol().Declarations()) == settings.EmptyLength {
		return nil
	}

	return possible[settings.FirstElement].Symbol().Declarations()[settings.FirstElement]
}

// interfaceShape is the type of the objects of an interface.
func (analyzer *Analyzer) interfaceShape(declaration *shimast.Node) *shape {
	if known, found := analyzer.classShapes[declaration]; found {
		return known
	}

	resolved := newShape(shapeObject, thisKeyword)
	resolved.declaration = declaration
	analyzer.classShapes[declaration] = resolved
	resolved.fields = analyzer.declarationFields(declaration.Symbol().Declarations())

	return resolved
}
