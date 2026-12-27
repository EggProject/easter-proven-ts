package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function can leave one object in two places that live on after the call: two
// parameters, a parameter and its result, a parameter and what it gives away.
// Each place alone is allowed, and two of the same type are, too: whoever writes
// the object through one of them keeps what the other relies on. They are a
// mistake when the type of one place allows a write that breaks a condition of
// the type of the other.

// placedValue is a place outside the function walked that holds a value.
type placedValue struct {
	// declared is the type of the place, or nil when it is not known.
	declared *shape
	at       *shimast.Node
	// from is the expression that gives the value, which can be a part of the
	// one that is put into the place.
	from *shimast.Node
	into string
	// written are the places inside the value that the function which gets it can write, or
	// none when it is not only lent.
	written writtenPlaces
	// lent is set when a function that nobody can name can hold the value there, and the
	// function walked goes on using it.
	lent bool
}

// places records that a place holds the value of some holders from now on, and
// reports another place that holds one of them through a type that does not fit.
// Two places at one node are the same value on two of the ways a call can take.
func (walker *ownershipWalker) places(holders []*holder, place placedValue) {
	if walker.summary != nil {
		return
	}

	parts := walker.partsOf(place.at)

	for _, current := range holders {
		if current.mutable {
			own := walker.analyzer.placesUnder(current, parts, place)
			for _, part := range own {
				walker.reportSecondPlace(current, part)
			}

			walker.reportRepeated(current, parts, place)
			walker.state.addPlaced(map[*holder][]placedValue{current: own})
		}
	}
}

// placesUnder are the places that the value of a holder has in a place that
// gets the parts: { first: item } puts the item into the field and not into the
// whole place, whose type says nothing about it when every field can be absent.
func (analyzer *Analyzer) placesUnder(current *holder, parts []heldPart, place placedValue) []placedValue {
	var places []placedValue

	for _, part := range parts {
		if part.holder == current {
			under := place
			under.declared, under.from = analyzer.typeUnder(place.declared, part.path), part.at
			places = append(places, under)
		}
	}

	if places == nil {
		return []placedValue{place}
	}

	return places
}

func (walker *ownershipWalker) reportSecondPlace(current *holder, place placedValue) {
	known := walker.state.placed[current]

	index := slices.IndexFunc(known, func(other placedValue) bool {
		return other.at != place.at &&
			!walker.canStandAt(other.declared, place.declared, current, other.from, place.from)
	})
	if index < settings.FirstElement {
		return
	}

	other := known[index]
	if walker.reported[place.at] || walker.reported[other.at] {
		return
	}

	walker.reported[place.at] = true
	walker.report(place.at, diagnostic.SecondHolder,
		nodeText(walker.file, place.at)+" goes into "+place.into+", and "+other.into+" at "+
			walker.analyzer.location(walker.file, other.at)+
			" holds it, too: the type of one of them allows a write that breaks a condition of the other",
		"give one of them a new object with the same fields")
}

// shownType is the type that shows where the value of a holder fits: the
// declared one, or the type that shows nothing.
func (current *holder) shownType() *shape {
	if current.ofBinding().retyped {
		return newShape(shapeAnything, "unknown")
	}

	return current.declared
}

// canStandAt reports whether the value of a holder can be in two places, which
// expressions put there. An expression can show another type than the holder:
// the one of the member it reads.
func (walker *ownershipWalker) canStandAt(
	first, second *shape, current *holder, expressions ...*shimast.Node,
) bool {
	return walker.analyzer.canShare(first, second, current.shownType()) &&
		all(expressions, func(expression *shimast.Node) bool {
			written := walker.analyzer.writtenType(expression)

			return written == nil || walker.analyzer.canShare(first, second, written)
		})
}

// canShare reports whether two references of the types first and second can
// reach one object: no write through one of them breaks a condition the other
// one relies on. A type that is not known relies on what the type of the value
// asks for.
func (analyzer *Analyzer) canShare(first, second, value *shape) bool {
	reliedFirst, reliedSecond := first, second
	if reliedFirst == nil {
		reliedFirst = value
	}

	if reliedSecond == nil {
		reliedSecond = value
	}

	return analyzer.keepsConditionsOf(value, first, reliedSecond) &&
		analyzer.keepsConditionsOf(value, second, reliedFirst)
}

// addPlaced joins the places of another path into those of this one.
func (state *ownershipState) addPlaced(placed map[*holder][]placedValue) bool {
	grown := false

	for current, others := range placed {
		for _, other := range others {
			if !slices.Contains(state.placed[current], other) {
				state.placed[current] = append(slices.Clone(state.placed[current]), other)
				grown = true
			}
		}
	}

	return grown
}

// replacePlaced puts another holder in the place of one.
func (state *ownershipState) replacePlaced(old, replacement *holder) {
	if places, found := state.placed[old]; found {
		delete(state.placed, old)
		state.addPlaced(map[*holder][]placedValue{replacement: places})
	}

	if changes, found := state.loosened[old]; found {
		delete(state.loosened, old)
		state.addLoosened(map[*holder][]looseChange{replacement: changes})
	}
}

// returnsValue records that the caller of the function walked holds a value.
func (walker *ownershipWalker) returnsValue(value *shimast.Node, holders []*holder) {
	if walker.summary != nil || walker.function == nil || !shimast.IsFunctionLike(walker.function) {
		return
	}

	walker.places(holders, placedValue{
		declared: walker.resultShape(), at: value, from: value, into: "the result of " + walker.name,
		lent: false, written: "",
	})
}

// resultShape is the type of what the function walked returns, or nil when it
// is not known.
func (walker *ownershipWalker) resultShape() *shape {
	if walker.function == nil || !shimast.IsFunctionLike(walker.function) {
		return nil
	}

	promised := walker.analyzer.returnedType(walker.function)
	if promised == nil {
		return nil
	}

	return walker.analyzer.shapeOf(promised)
}

// capturedType is the type through which a function that runs later writes what
// it captured: the type the name has there as long as the function only reads
// and writes plain values of it, and not known when it gives an object away.
func (walker *ownershipWalker) capturedType(function, name *shimast.Node) *shape {
	symbol := walker.symbolOf(name)
	if symbol == nil || walker.givesObject(function, symbol) {
		return nil
	}

	return walker.analyzer.writtenType(name)
}

// givesObject reports whether a node names a variable for an object, and not
// for a number, a text or another value that is none.
func (walker *ownershipWalker) givesObject(node *shimast.Node, symbol *shimast.Symbol) bool {
	if node.Kind == shimast.KindIdentifier && !isDeclarationName(node) && walker.symbolOf(node) == symbol {
		for isMemberAccess(node.Parent) && node.Parent.Expression() == node && !isCallee(node.Parent) {
			node = node.Parent
		}

		return walker.analyzer.isReference(node)
	}

	return node.ForEachChild(func(child *shimast.Node) bool { return walker.givesObject(child, symbol) })
}

// throwsValue records that whoever catches an error holds what is in it.
func (walker *ownershipWalker) throwsValue(value *shimast.Node, holders []*holder) {
	if isCaughtHere(value) {
		return
	}

	walker.places(holders, placedValue{
		declared: walker.analyzer.writtenType(value), at: value, from: value,
		into: "the error " + walker.name + " throws",
		lent: false, written: "",
	})
}

// isCaughtHere reports whether a catch clause of the function around a node gets
// what the node throws.
func isCaughtHere(node *shimast.Node) bool {
	for current := node; current.Parent != nil && !shimast.IsFunctionLike(current); current = current.Parent {
		if current.Parent.Kind == shimast.KindTryStatement &&
			current.Parent.AsTryStatement().TryBlock == current && current.Parent.AsTryStatement().CatchClause != nil {
			return true
		}
	}

	return false
}

// sharesParts gives the names of a pattern that is read from a new value a
// holder in common when two of them can stand for one object, and a write
// through one of them breaks a condition of the other: const { first, second } =
// pair(). Names whose types keep each other's conditions need none.
func (walker *ownershipWalker) sharesParts(pattern *shimast.Node, names []*shimast.Node, from []*holder) {
	if len(from) > settings.EmptyLength || walker.summary != nil {
		return
	}

	mutable := slices.DeleteFunc(slices.Clone(names), func(name *shimast.Node) bool {
		own := walker.holderOf(walker.symbolOf(name))

		return own == nil || !own.mutable
	})
	sharing := slices.DeleteFunc(slices.Clone(mutable), func(name *shimast.Node) bool {
		return !slices.ContainsFunc(mutable, func(other *shimast.Node) bool {
			return other != name && walker.canBeOne(name, other) &&
				!walker.analyzer.givesSeparate(pattern, name, other)
		})
	})

	if len(sharing) == settings.EmptyLength {
		return
	}

	shared := walker.sharedPart(pattern)
	for _, name := range sharing {
		symbol := walker.symbolOf(name)
		walker.state.holders[symbol] = unionOfHolders(walker.state.holders[symbol], []*holder{shared})
	}
}

// canBeOne reports whether two names of a pattern can stand for one object, or
// one for a part of the other. Two names of one type can, too: what the function
// does with each of them decides whether the types keep the conditions.
func (walker *ownershipWalker) canBeOne(first, second *shimast.Node) bool {
	analyzer := walker.analyzer
	firstHolder, secondHolder := walker.holderOf(walker.symbolOf(first)), walker.holderOf(walker.symbolOf(second))

	if firstHolder.declared != nil && secondHolder.declared != nil &&
		!analyzer.canShare(firstHolder.declared, secondHolder.declared, nil) {
		return true
	}

	firstType, secondType := analyzer.checker.GetTypeAtLocation(first), analyzer.checker.GetTypeAtLocation(second)

	return analyzer.holdsFitting(firstType, secondType) || analyzer.holdsFitting(secondType, firstType)
}

// holdsFitting reports whether an object somewhere in a value of a type can be
// an object of another type. It can when the search ends before the whole type
// is read.
func (analyzer *Analyzer) holdsFitting(container, wanted *shimchecker.Type) bool {
	seen := map[*shimchecker.Type]bool{}

	return analyzer.typeHolds(container, func(part *shimchecker.Type) bool {
		return part.Flags()&shimchecker.TypeFlagsUnionOrIntersection == noFlags && analyzer.isReferenceType(part) &&
			(analyzer.fits(part, wanted) || analyzer.fits(wanted, part))
	}, seen) || len(seen) >= settings.MaximumSearchedTypes
}

// sharedPart is the holder the names of a pattern have in common. The code at
// the pattern gives it another value every time it runs.
func (walker *ownershipWalker) sharedPart(pattern *shimast.Node) *holder {
	shared, found := walker.sharedParts[pattern]
	if !found {
		shared = &holder{
			symbol: walker.unnamedValue(), declared: nil, name: nodeText(walker.file, pattern), kind: holderLocal,
			position: receiverPosition, iterated: nil, mutable: true, origin: nil, apart: nil,
			shared: true, declaration: false, retyped: false,
		}
		walker.sharedParts[pattern] = shared

		return shared
	}

	walker.state.replace(shared, walker.formerHolder(pattern, shared))

	return shared
}

// looseChange is a change of a value through a type that does not keep every
// condition the value can have.
type looseChange struct {
	at       *shimast.Node
	declared *shape
}

// addLoosened adds the changes of another path.
func (state *ownershipState) addLoosened(loosened map[*holder][]looseChange) bool {
	grown := false

	for current, changes := range loosened {
		for _, change := range changes {
			if known := state.loosened[current]; !slices.Contains(known, change) {
				state.loosened[current] = append(slices.Clone(known), change)
				grown = true
			}
		}
	}

	return grown
}

// repeats reports whether two changes are one, found again in a loop: the type
// can be made anew every time.
func (analyzer *Analyzer) repeats(change, known looseChange) bool {
	if change.at != known.at || change.declared == nil || known.declared == nil {
		return change == known
	}

	return change.declared.name == known.declared.name &&
		analyzer.keepsConditionsOf(known.declared, change.declared, known.declared) &&
		analyzer.keepsConditionsOf(known.declared, known.declared, change.declared)
}

// breaksLent reports a change of a value that a function which nobody can name can still
// hold, through a type that does not keep the conditions this function relies on.
func (walker *ownershipWalker) breaksLent(node *shimast.Node, holders []*holder, declared *shape) {
	if walker.summary != nil || walker.reported[node] {
		return
	}

	for _, current := range holders {
		index := slices.IndexFunc(walker.state.placed[current], func(place placedValue) bool {
			return place.lent && !walker.analyzer.keepsConditionsOf(current.shownType(), declared, place.declared)
		})
		if index < settings.FirstElement {
			continue
		}

		place := walker.state.placed[current][index]

		walker.reported[node] = true
		walker.report(node, diagnostic.SecondHolder,
			nodeText(walker.file, node)+" changes the object that went into "+place.into+" at "+
				walker.analyzer.location(walker.file, place.at)+
				", which can still hold it, through a type that allows a write that breaks a condition of it",
			"make the change through a type with the same conditions, or pass a new object with the same fields")

		return
	}
}

// loosens records such a change of a value that the names of a pattern share.
func (walker *ownershipWalker) loosens(node *shimast.Node, holders []*holder, declared *shape) {
	change := looseChange{at: node, declared: declared}

	for _, current := range holders {
		if current.shared && !slices.ContainsFunc(walker.state.loosened[current], func(known looseChange) bool {
			return walker.analyzer.repeats(change, known)
		}) {
			walker.state.addLoosened(map[*holder][]looseChange{current: {change}})
		}
	}
}

// usedLoosened reports a name of a pattern that is used after its value can
// have been changed through another one in a way its type does not allow.
func (walker *ownershipWalker) usedLoosened(identifier *shimast.Node, holders []*holder) {
	own := walker.holderOf(walker.symbolOf(identifier))

	var changes []looseChange
	for _, current := range holders {
		changes = append(changes, walker.state.loosened[current]...)
	}

	index := slices.IndexFunc(changes, func(change looseChange) bool {
		return own != nil && !walker.analyzer.keepsConditions(change.declared, own.declared)
	})
	if index < settings.FirstElement {
		return
	}

	change := changes[index]

	walker.reported[identifier] = true
	walker.report(identifier, diagnostic.SecondHolder,
		nodeText(walker.file, identifier)+" can be the object that "+nodeText(walker.file, change.at)+" changes at "+
			walker.analyzer.location(walker.file, change.at)+
			", through a type that allows a write that breaks a condition of "+nodeText(walker.file, identifier),
		"let the function that gives both return two objects of its own, or read what you need before the change")
}

// assignedNames are the variables of the function walked that a pattern of an
// assignment gives a value.
func (walker *ownershipWalker) assignedNames(pattern *shimast.Node) []*shimast.Node {
	var names []*shimast.Node

	forEachTarget(pattern, func(part *shimast.Node) {
		if part.Kind == shimast.KindIdentifier && walker.isLocal(walker.symbolOf(part)) {
			names = append(names, part)
		}
	})

	return names
}
