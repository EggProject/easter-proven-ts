package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A write of a value whose type cannot be called, under a name that is not known, is an
// ordinary one in a program: all[goods.id] = goods. It counts as a function as soon as the
// project hides one function behind such a type (hidesFunctions), so it may only reach the
// objects that can get it. Object.assign, Object.create or another prototype
// somewhere in the project brings it into another object only when that one gets the members
// of the object that was written into, also through further objects.

// transfer is a place where an object gets the members of another one, as its own or through
// its prototype.
type transfer struct {
	// from is the type of the object that is read, and to the one of the object that gets
	// the members. Each is nil when it can be any object.
	from *shimchecker.Type
	to   *shimchecker.Type
	// object is the object that gets them, or nil when it is not known (knownObject).
	object *shimast.Node
	// instance is the class whose constructor gives this as the object, or nil.
	instance *shimast.Node
	// makes is set when the object is a new one.
	makes bool
}

// isConcealed reports whether a function is written under a name that is not known, as a
// value whose type cannot be called.
func (member *memberFunction) isConcealed() bool { return member.unnamed && member.uncallable }

// collectTransfers records what a function of the library with a name copies, or gives an
// object through its prototype.
func (analyzer *Analyzer) collectTransfers(writer string, arguments []*shimast.Node) {
	if len(arguments) == settings.EmptyLength || !slices.Contains(
		[]string{createMethod, constructMethod, assignMethod, setPrototypeMethod}, writer) {
		return
	}

	first := arguments[settings.FirstElement]

	switch {
	case writer == createMethod:
		analyzer.addTransfers(transfer{from: nil, to: nil, object: nil, makes: true, instance: nil}, first)
	case writer == constructMethod && !analyzer.movesMembers(writer, arguments):
	case writer == constructMethod:
		analyzer.addTransfer(transfer{from: nil, to: nil, object: nil, makes: false, instance: nil})
	case isSpread(first):
		analyzer.collectSpreadTransfers(arguments)
	default:
		analyzer.addTransfers(analyzer.transferInto(first), arguments[singleArgument:]...)
	}
}

// collectSpreadTransfers is for a call whose first argument is a spread: the list can hold
// the object that is written and the ones that are read.
func (analyzer *Analyzer) collectSpreadTransfers(arguments []*shimast.Node) {
	for _, target := range analyzer.givenTypes(arguments[settings.FirstElement]) {
		analyzer.addTransfers(transfer{from: nil, to: target, object: nil, makes: false, instance: nil}, arguments...)
	}
}

// transferInto is a transfer into the object that an expression gives.
func (analyzer *Analyzer) transferInto(object *shimast.Node) transfer {
	made := transfer{
		from: nil, to: analyzer.holderOfUnnamed(object), object: analyzer.knownObject(object), makes: false,
		instance: nil,
	}
	if this := skipOuter(object); this.Kind == shimast.KindThisKeyword && isMadeObject(this) {
		made.instance = classAround(this)
	}

	return made
}

// addTransfers records that an object gets the members of each of some arguments.
func (analyzer *Analyzer) addTransfers(made transfer, sources ...*shimast.Node) {
	for _, source := range sources {
		for _, made.from = range analyzer.givenTypes(source) {
			if made.from == nil || analyzer.isObjectType(made.from) {
				analyzer.addTransfer(made)
			}
		}
	}
}

// givenTypes are the types that an argument gives, for a spread those of the elements, or
// nil when they are not known.
func (analyzer *Analyzer) givenTypes(argument *shimast.Node) []*shimchecker.Type {
	if !isSpread(argument) {
		return []*shimchecker.Type{analyzer.checker.GetTypeAtLocation(argument)}
	}

	list := analyzer.checker.GetTypeAtLocation(argument.Expression())
	if list == nil || !shimchecker.Checker_isArrayType(analyzer.checker, list) && !shimchecker.IsTupleType(list) {
		return []*shimchecker.Type{nil}
	}

	return analyzer.typeArguments(list)
}

func (analyzer *Analyzer) addTransfer(added transfer) {
	index := analyzer.effects.members
	if !slices.Contains(index.transfers, added) {
		index.transfers = append(index.transfers, added)
	}
}

// collectReached finds the transfers that can bring a concealed function into another
// object. It starts at the objects that the project writes one into, and goes on from each
// object that gets their members or another type.
func (analyzer *Analyzer) collectReached() []transfer {
	var reached []transfer

	waiting, seen := slices.Clone(analyzer.memberIndex().transfers), map[*shimchecker.Type]bool{}

	for open := analyzer.concealedPlaces(); len(open) > settings.EmptyLength; {
		made := open[settings.FirstElement]
		open = open[singleMember:]

		if seen[made] {
			continue
		}

		seen[made] = true

		waiting = slices.DeleteFunc(waiting, func(current transfer) bool {
			reads := analyzer.isSeenAs(made, current.from)
			if reads {
				reached, open = append(reached, current), append(open, current.to)
			}

			return reads
		})
	}

	return reached
}

// concealedPlaces are the types of the objects that the project writes a concealed function
// into, where nil is any object. They matter only for a transfer.
func (analyzer *Analyzer) concealedPlaces() []*shimchecker.Type {
	index := analyzer.memberIndex()
	if len(index.transfers) == settings.EmptyLength {
		return nil
	}

	var places []*shimchecker.Type

	for _, member := range index.kinds[calledMember] {
		if member.isConcealed() {
			places = append(places, member.into)
		}
	}

	return places
}

// isSeenAs reports whether an object that has one type where the project writes into it can
// have another type somewhere else, without a copy of its members; nil is a type that can be
// the one of any object.
func (analyzer *Analyzer) isSeenAs(made, seen *shimchecker.Type) bool {
	if made == nil || seen == nil {
		return true
	}

	if isShownAccepted(analyzer.fitted(made), analyzer.fitted(seen)) {
		return true
	}

	if analyzer.isApart(made, seen) {
		return false
	}

	index := analyzer.memberIndex()

	asked := typePair{first: made, second: seen}
	if known, found := index.underType[asked]; found {
		return known
	}

	under := analyzer.canBeOneObject(made, seen) || analyzer.isUntyped(seen) ||
		analyzer.isRetyped(made, seen) || analyzer.isRetyped(seen, made) || analyzer.isTakenAs(made, seen)
	index.underType[asked] = under

	return under
}

// isTakenAs reports whether an object of a type can have the members of the class or of the
// namespace that has the other type: a class inherits the static members of its base class,
// and a namespace exports those of another one, also where TypeScript accepts neither for the
// other because their constructors or their other members differ.
func (analyzer *Analyzer) isTakenAs(made, seen *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.takersOf(made), func(taker *shimast.Node) bool {
		return analyzer.canBeOneObject(analyzer.typeOfObject(taker), seen)
	})
}

// takersOf are the classes that inherit from a class of a type, or the namespaces that can
// export a member of the one that has the type.
func (analyzer *Analyzer) takersOf(made *shimchecker.Type) []*shimast.Node {
	index := analyzer.memberIndex()

	if made.Symbol() != nil && made.Symbol().Flags()&shimast.SymbolFlagsValueModule != noFlags {
		return index.importers
	}

	if len(shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, made, shimchecker.SignatureKindConstruct)) == settings.EmptyLength {
		return nil
	}

	var takers []*shimast.Node

	for _, base := range index.bases {
		if analyzer.isAccepted(analyzer.typeOfObject(base), made) {
			takers = append(takers, index.subclasses[base]...)
		}
	}

	return takers
}

// getsConcealed reports whether a copy can bring a concealed function into an object of a
// type, here the known object holder when it is not nil: that one is never a new one, and a
// copy into another known object leaves it as it is.
func (analyzer *Analyzer) getsConcealed(receiver *shimchecker.Type, holder *shimast.Node) bool {
	return slices.ContainsFunc(analyzer.memberIndex().reached(), func(current transfer) bool {
		if holder != nil && (current.makes || current.object != nil) {
			return current.object == holder
		}

		return analyzer.isSeenAs(current.to, receiver)
	})
}

// canGetConcealed is getsConcealed for some object of a type. Every member is asked about
// each type, so the answer is found once.
func (analyzer *Analyzer) canGetConcealed(receiver *shimchecker.Type) bool {
	index := analyzer.memberIndex()

	gets, found := index.concealedIn[receiver]
	if !found {
		gets = analyzer.getsConcealed(receiver, nil)
		index.concealedIn[receiver] = gets
	}

	return gets
}

// fillsLibrary reports whether a copy can bring a concealed function into an object of the
// library.
func (analyzer *Analyzer) fillsLibrary() bool {
	return slices.ContainsFunc(analyzer.memberIndex().reached(), func(current transfer) bool {
		return current.to == nil || analyzer.fromLibrary(current.to)
	})
}

// movesInto reports whether a function that is written into one object can come into every
// other one. A concealed one comes only into those that a transfer reaches.
func (index *memberIndex) movesInto(member memberFunction) bool {
	return index.moves && !member.isConcealed()
}

// concealedRun is the question whether what the library runs of a member can be a concealed
// function in an object of a type.
type concealedRun struct {
	object *shimchecker.Type
	member memberKey
}

// shownFor is a member that the language or the library runs, without the concealed
// functions when none of them can stand in an object of one of the types.
func (analyzer *Analyzer) shownFor(member memberKey, objects ...*shimchecker.Type) memberKey {
	if !slices.ContainsFunc(objects, func(object *shimchecker.Type) bool {
		return analyzer.runsConcealed(concealedRun{member: member, object: object})
	}) {
		member.kind |= onlyShown
	}

	return member
}

func (analyzer *Analyzer) runsConcealed(asked concealedRun) bool {
	index := analyzer.memberIndex()
	if known, found := index.concealedFor[asked]; found {
		return known
	}

	members, objects := analyzer.runMembers(asked.member), []*shimchecker.Type{asked.object}
	if asked.member.kind.readsInside() && slices.ContainsFunc(members, func(member memberFunction) bool {
		return member.isConcealed()
	}) {
		objects = analyzer.objectsInside(asked.object)
	}

	runs := slices.ContainsFunc(members, func(member memberFunction) bool {
		return member.isConcealed() && analyzer.canStandIn(member, objects)
	})
	index.concealedFor[asked] = runs

	return runs
}

// canStandIn reports whether a function can stand in an object of one of the types.
func (analyzer *Analyzer) canStandIn(member memberFunction, objects []*shimchecker.Type) bool {
	return member.placed || slices.ContainsFunc(objects, func(object *shimchecker.Type) bool {
		return analyzer.canReach(member, member.into, object)
	})
}

// readsInside reports whether the members of a kind can be those of an object inside of the
// value, as in the text of a list. The other kinds run a member of the value itself.
func (kind memberKind) readsInside() bool {
	return !slices.Contains([]memberKind{
		libraryMember, placedMember, elementsMember, speciesMember, listMember, spreadableMember,
	}, kind.run())
}

// objectsInside are the types of an object and of the objects that stand in it, and nil for
// one that is not known because the type does not end.
func (analyzer *Analyzer) objectsInside(outer *shimchecker.Type) []*shimchecker.Type {
	search := analyzer.newTypeSearch()

	var found []*shimchecker.Type

	for open := []*shimchecker.Type{outer}; len(open) > settings.EmptyLength; {
		current := open[settings.FirstElement]
		open = open[singleMember:]

		if search.isEndless() {
			return append(found, nil)
		}

		if current != nil && !search.leaves(current) {
			search.enter(current)

			found = append(found, current)
			open = slices.Concat(open, analyzer.partsOfType(current), analyzer.typesOfMembers(current))
		}
	}

	return found
}

// typesOfMembers are the types of the members of an object, also under every text. An object
// that the library made shows what it holds in its type arguments.
func (analyzer *Analyzer) typesOfMembers(object *shimchecker.Type) []*shimchecker.Type {
	if analyzer.isLibraryObject(object) {
		return nil
	}

	properties := shimchecker.Checker_getPropertiesOfType(analyzer.checker, object)
	types := make([]*shimchecker.Type, settings.EmptyLength, len(properties))

	for _, property := range properties {
		types = append(types, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
	}

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, object) {
		types = append(types, indexed.ValueType())
	}

	return types
}

// typesOfValues are the types of some values, also below an assertion, and of what a spread
// takes out of a list.
func (analyzer *Analyzer) typesOfValues(values []*shimast.Node) []*shimchecker.Type {
	var types []*shimchecker.Type

	for _, value := range values {
		if isSpread(value) {
			value = value.Expression()
			types = append(types, analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(value))...)
		}

		types = append(types, analyzer.checker.GetTypeAtLocation(value),
			analyzer.checker.GetTypeAtLocation(skipOuter(value)))
	}

	return types
}

// ownersOfMethod are the types of the object that a method of the library is read from, and
// nil when the callee does not show it.
func (analyzer *Analyzer) ownersOfMethod(callee *shimast.Node) []*shimchecker.Type {
	switch {
	case isMemberAccess(callee):
		return analyzer.typesOfValues([]*shimast.Node{callee.Expression()})
	case callee.Kind == shimast.KindIdentifier && inStandardLibrary(analyzer.valueSymbol(callee)):
		return analyzer.globalObjectTypes()
	default:
		return []*shimchecker.Type{nil}
	}
}

// globalObjectTypes are the types that the global object has under the names of the library.
func (analyzer *Analyzer) globalObjectTypes() []*shimchecker.Type {
	var types []*shimchecker.Type

	for _, name := range globalObjects() {
		if symbol := analyzer.checker.GetGlobalSymbol(name, shimast.SymbolFlagsValue, nil); symbol != nil {
			types = append(types, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
		}
	}

	return types
}

// replacesGlobal reports whether the project can put a function under a name into the global
// object. Unlike another object of its type, that one is never made by Object.create: it is
// created before any code runs (https://tc39.es/ecma262/multipage/global-object.html#sec-global-object),
// so a function comes into it only by a write or a copy into an object that exists.
func (analyzer *Analyzer) replacesGlobal(name string) bool {
	index := analyzer.memberIndex()

	replaced, found := index.replacedGlobals[name]
	if !found {
		replaced = slices.ContainsFunc(
			analyzer.runMembers(memberKey{name: name, kind: placedMember}), analyzer.canBeInGlobal)
		index.replacedGlobals[name] = replaced
	}

	return replaced
}

// canBeInGlobal is replacesGlobal for one function. A literal, a class or a namespace of the project
// is not the global object, so what is written into one of them needs a copy to come there.
func (analyzer *Analyzer) canBeInGlobal(member memberFunction) bool {
	index := analyzer.memberIndex()

	switch {
	case member.placed:
		return true
	case member.isConcealed():
		return index.fillsGlobal() || member.object == nil && analyzer.isSeenAsGlobal(member.into)
	default:
		return member.object == nil || index.copiesIntoGlobal()
	}
}

// fillsGlobal reports whether a copy can bring a concealed function into the global object.
func (analyzer *Analyzer) fillsGlobal() bool {
	return slices.ContainsFunc(analyzer.memberIndex().reached(), analyzer.isIntoGlobal)
}

// copiesIntoGlobal is fillsGlobal for the members of any object.
func (analyzer *Analyzer) copiesIntoGlobal() bool {
	return slices.ContainsFunc(analyzer.memberIndex().transfers, analyzer.isIntoGlobal)
}

// isIntoGlobal reports whether the object that a transfer changes can be the global object.
func (analyzer *Analyzer) isIntoGlobal(current transfer) bool {
	return !current.makes && !analyzer.makesInstance(current.instance) && analyzer.isSeenAsGlobal(current.to)
}

// isSeenAsGlobal reports whether an object of a type can be the global object (isSeenAs).
func (analyzer *Analyzer) isSeenAsGlobal(made *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.globalObjectTypes(), func(global *shimchecker.Type) bool {
		return analyzer.isSeenAs(made, global)
	})
}

// makesInstance reports whether super(...) in a class gives a new object: no constructor returns
// another value, none gets another prototype, and the last base is a class of the library that
// makes one. What the project puts in the place of that class does not count here: the transfer or
// the write that put it there is found itself, and before it ran, the class was the one of the library.
func (analyzer *Analyzer) makesInstance(class *shimast.Node) bool {
	if class == nil {
		return false
	}

	for seen := map[*shimast.Node]bool{}; !seen[class]; {
		seen[class] = true
		base := extendedBy(class)

		switch next := analyzer.projectClass(base); {
		case constructorReturns(class) || analyzer.isRebased(class):
			return false
		case base == nil:
			return true
		case next == nil:
			return base.Kind == shimast.KindIdentifier && inStandardLibrary(analyzer.valueSymbol(base)) &&
				!slices.Contains(append(codeMakers(), writerOwners()...), base.Text())
		default:
			class = next
		}
	}

	return false
}

// isPlacedOver reports whether the project can put a function under a name into an object of
// the library that has one of the types.
func (analyzer *Analyzer) isPlacedOver(name string, objects []*shimchecker.Type) bool {
	member := analyzer.shownFor(memberKey{name: name, kind: placedMember}, objects...)

	return len(analyzer.runMembers(member)) > settings.EmptyLength
}

// collectNewPrototype records what an object gets from the value that is written into its
// member __proto__.
func (analyzer *Analyzer) collectNewPrototype(object, value *shimast.Node) {
	given := analyzer.transferInto(object)

	if value == nil {
		analyzer.addTransfer(given)
	} else {
		analyzer.addTransfers(given, value)
	}
}

// canBeReplaced reports whether a function of the project can stand under the name of a
// function of the library, a concealed one only in an object that the callee can be read
// from.
func (analyzer *Analyzer) canBeReplaced(callee *shimast.Node, name string) bool {
	owners := analyzer.ownersOfMethod(callee)

	return slices.ContainsFunc(analyzer.memberIndex().under(memberKey{name: name, kind: calledMember}),
		func(member memberFunction) bool { return !member.isConcealed() || analyzer.canStandIn(member, owners) })
}
