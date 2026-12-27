package analyze

import (
	"cmp"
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
			addTo(walker.state.placed, current, own...)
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
	known := walker.state.placed.at(current).elements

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
	return cmp.Or(current.ofBinding().retyped, current.declared)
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

// replacePlaced puts another holder in the place of one.
func (state *ownershipState) replacePlaced(old, replacement *holder) {
	moveList(state.placed, old, replacement)
	moveList(state.loosened, old, replacement)
}

// moveList adds the list of a holder to that of another one.
func moveList[Element comparable](lists *sharedMap[*holder, sharedList[Element]], old, replacement *holder) {
	if list, found := lists.get(old); found {
		lists.remove(old)
		addTo(lists, replacement, list.elements...)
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
	if symbol == nil || walker.analyzer.givesObject(function, symbol) {
		return nil
	}

	return walker.analyzer.writtenType(name)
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
		addTo(walker.state.holders, symbol, shared)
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
// an object of another type. It can be when the search does not end.
func (analyzer *Analyzer) holdsFitting(container, wanted *shimchecker.Type) bool {
	pair := typePair{first: container, second: wanted}

	holds, found := analyzer.fitting[pair]
	if !found {
		search := analyzer.newTypeSearch()
		holds = search.holds(container, func(part *shimchecker.Type) bool {
			return part.Flags()&shimchecker.TypeFlagsUnionOrIntersection == noFlags && analyzer.isReferenceType(part) &&
				(analyzer.fits(part, wanted) || analyzer.fits(wanted, part))
		}) || search.isEndless()
		analyzer.fitting[pair] = holds
	}

	return holds
}

// sharedPart is the holder the names of a pattern have in common. The code at
// the pattern gives it another value every time it runs.
func (walker *ownershipWalker) sharedPart(pattern *shimast.Node) *holder {
	shared, found := walker.sharedParts[pattern]
	if !found {
		shared = &holder{
			symbol: walker.unnamedValue(), declared: nil, name: nodeText(walker.file, pattern), kind: holderLocal,
			position: receiverPosition, iterated: nil, mutable: true, origin: nil, apart: nil,
			shared: true, declaration: false, retyped: nil,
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
		places := walker.state.placed.at(current).elements

		index := slices.IndexFunc(places, func(place placedValue) bool {
			return place.lent && !walker.analyzer.keepsConditionsOf(current.shownType(), declared, place.declared)
		})
		if index < settings.FirstElement {
			continue
		}

		place := places[index]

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
		known := walker.state.loosened.at(current).elements
		if current.shared && !slices.ContainsFunc(known, func(before looseChange) bool {
			return walker.analyzer.repeats(change, before)
		}) {
			addTo(walker.state.loosened, current, change)
		}
	}
}

// changesOf are the recorded changes of holders.
func (state *ownershipState) changesOf(holders []*holder) []looseChange {
	lists := make([][]looseChange, len(holders))
	for index, current := range holders {
		lists[index] = state.loosened.at(current).elements
	}

	return slices.Concat(lists...)
}

// usedLoosened reports a name of a pattern that is used after its value can
// have been changed through another one in a way its type does not allow.
func (walker *ownershipWalker) usedLoosened(identifier *shimast.Node, holders []*holder) {
	own := walker.holderOf(walker.symbolOf(identifier))

	changes := walker.state.changesOf(holders)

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
