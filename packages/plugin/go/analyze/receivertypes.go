package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// receiverTypes are the types through which a method changes its receiver. A parameter
// states its type, and a body has to keep its conditions, but the receiver of a method has
// the type of the class that the method is written in, which can lack a condition of the
// class that inherits it.
type receiverTypes struct {
	// owners are the declarations of the types, nil for one that is not known. The nodes
	// are compared, because each walk over a body makes some of the types anew.
	owners map[*shimast.Node]bool
	// strange is set when a function that nobody can name can change the receiver: the
	// functions that can stand there decide (canStrangerBreak, detachedOwners).
	strange bool
}

// ownedBy is a change through the type of one declaration, or nil when it is not known.
func ownedBy(owner *shimast.Node) *receiverTypes {
	return &receiverTypes{owners: map[*shimast.Node]bool{owner: true}, strange: false}
}

// joined are the types of a call that can run either method. A nil set has none.
func (types *receiverTypes) joined(other *receiverTypes) *receiverTypes {
	if types == nil || other == nil || types == other {
		return cmp.Or(types, other)
	}

	result := &receiverTypes{owners: maps.Clone(types.owners), strange: types.strange || other.strange}
	maps.Copy(result.owners, other.owners)

	return result
}

// sameTypes is the first set when both have the same types, or nil.
func sameTypes(first, second *receiverTypes) *receiverTypes {
	if first == nil || second == nil || first.strange != second.strange || !maps.Equal(first.owners, second.owners) {
		return nil
	}

	return first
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

	walker.changedThrough([]*holder{walker.receiver}, ownedBy(owner))
}

// changeOf records in a summary how a callee changes its argument.
func (walker *ownershipWalker) changeOf(lent *lentArgument) {
	if lent.isPlainReceiver() {
		walker.changedThrough(lent.holders, lent.effect.through)
	} else {
		walker.changedAs(lent.holders, lent.placed())
	}
}

// isPlainReceiver reports whether an argument is the receiver of a method that does not
// state its type.
func (lent *lentArgument) isPlainReceiver() bool {
	return lent.parameter == thisKeyword && lent.declared == nil && !lent.effect.loosened
}

// breaksLentThrough is breaksLent for a callee that changes an argument.
func (walker *ownershipWalker) breaksLentThrough(node *shimast.Node, lent *lentArgument) {
	if !lent.isPlainReceiver() {
		walker.breaksLent(node, lent.holders, lent.placed())

		return
	}

	types := lent.effect.through
	if types == nil {
		return
	}

	for owner := range types.owners {
		walker.breaksLent(node, lent.holders, walker.analyzer.memberOwnerType(owner))
	}

	if types.strange {
		walker.breaksLentStrangely(node, lent.holders)
	}
}

// breaksLentStrangely is breaksLent for a method that nobody can name. The questions about
// all functions of the project are expensive, so they are asked only for a lent object.
func (walker *ownershipWalker) breaksLentStrangely(node *shimast.Node, holders []*holder) {
	if walker.summary != nil || !slices.ContainsFunc(holders, func(current *holder) bool {
		return slices.ContainsFunc(walker.state.placed[current], func(place placedValue) bool { return place.lent })
	}) {
		return
	}

	for owner := range walker.analyzer.detachedOwners() {
		walker.breaksLent(node, holders, walker.analyzer.memberOwnerType(owner))
	}

	walker.breaksLent(node, slices.DeleteFunc(slices.Clone(holders), func(current *holder) bool {
		return !walker.analyzer.canStrangerBreak(current.shownType())
	}), nil)
}

// detachedOwners are the types through which the methods change their receiver that the
// project reads as values, so that they can run on every object.
func (analyzer *Analyzer) detachedOwners() map[*shimast.Node]bool {
	owners := map[*shimast.Node]bool{}

	for _, user := range analyzer.memberIndex().thisUsers {
		if through := analyzer.effectsOf(user).receiver.through; analyzer.isDetached(user) && through != nil {
			maps.Copy(owners, through.owners)
		}
	}

	return owners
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
	if expected == nil || expected.Symbol() == nil ||
		len(expected.Symbol().Declarations()) == settings.EmptyLength {
		return nil
	}

	return expected.Symbol().Declarations()[settings.FirstElement]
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
