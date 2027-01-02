package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// notExposed is the exposure epoch of a container no reference without its
// contract points to.
const notExposed = -2

// notNumbered is the number of an identity of which nobody knows when the prover met it.
const notNumbered = 0

// exposedReason ends the description of a value read from a container that
// may have been changed through an alias without its contract.
const exposedReason = " (may have been changed through a reference whose type has no contract)"

// notLoosened is the loosenedIn of an object that no walk loosened.
const notLoosened = 0

// identity is the runtime object an object or array value stands for. The
// copies a binding makes of a value (bound, stored) share it, because they
// are the same object. parentObject and parentArray are the container the
// value was read from, so that exposing a part exposes the path to it.
type identity struct {
	parentObject *objectValue
	parentArray  *arrayHandle
	// madeIn is the function that made the object when isLocal is set.
	madeIn *shimast.Node
	// contracts are the declared types of the parameters that callees borrowed the
	// object as, by the epochs after the calls: when the callee returns, the object
	// has that type and nothing else is known about it.
	contracts map[int]lentContract
	// snapshots are what was known about an array in earlier epochs.
	snapshots map[int]*arraySnapshot
	// origins are the objects it can be, hold or be a part of, although it was
	// not read from them: the argument a function returned.
	origins []*identity
	// elementOrigins are the arrays a new array got its elements from. The new
	// array itself is another object.
	elementOrigins []*identity
	// holders are the containers that the object was stored in.
	holders []holdingPlace
	// held are the expressions of the values stored in the object, or in an object
	// that was read from it, that the prover does not know.
	held []*shimast.Node
	// exposedSince is the epoch in which a reference whose type does not
	// carry the contract started to point to the object, or notExposed.
	exposedSince int
	// loosenedIn is the number of the last walk that loosened the object.
	loosenedIn int
	// aliasedSince is exposedSince when the reference is code the prover
	// analyses (a variable or parameter of a weaker type, a cast, delete),
	// not a call it does not analyse; notExposed otherwise.
	aliasedSince int
	// trustedIn is the epoch in which the function read a variable that is declared outside
	// of it (outer), or noEpoch.
	trustedIn int
	// loose is set when another reference can write what the declared type of
	// the object has as readonly.
	loose bool
	// captured marks an object bound to a name that a nested function uses other
	// than by reading it.
	captured bool
	// outer marks a constant declared outside the function: other functions
	// can write it during a call.
	outer bool
	// made is set when the function that is read made the object.
	made bool
	// isLocal is set when only variables of the function name the object, and no other
	// function names them (isLocalName).
	isLocal bool
	// received is set for the object that a parameter names: a caller can give another one for
	// each parameter.
	received bool
	// returned is set when a call made the object: only its declared type is known (onlyDeclared).
	returned bool
	// number says which of two arrays the prover met first, or is notNumbered.
	number int
}

// lentContract is the type that a call guarantees for an object it borrowed. call names it.
type lentContract struct {
	declared *shape
	call     string
}

// holdingPlace is a place of a declared type inside a container.
type holdingPlace struct {
	declared  *shape
	container *identity
}

func newIdentity() *identity {
	return &identity{
		parentObject: nil, parentArray: nil, origins: nil, elementOrigins: nil, holders: nil, held: nil,
		contracts: map[int]lentContract{}, exposedSince: notExposed, loosenedIn: notLoosened,
		aliasedSince: notExposed, loose: false, captured: false, outer: false, made: false, isLocal: false,
		madeIn:   nil,
		received: false, returned: false, number: notNumbered, trustedIn: noEpoch,
		snapshots: map[int]*arraySnapshot{},
	}
}

// madeIdentity is the identity of an object that the function makes.
func madeIdentity() *identity {
	made := newIdentity()
	made.made = true

	return made
}

// numbered gives an identity the next number.
func (prover *prover) numbered(met *identity) *identity {
	prover.identities++
	met.number = prover.identities

	return met
}

// differs reports whether an array that the function makes is another one than an array that it
// makes elsewhere, or that it knew before.
func (current *identity) differs(other *identity) bool {
	return current != other && (current.isNew(other) || other.isNew(current))
}

// isNew reports whether the function made an array apart from another one, or later.
func (current *identity) isNew(other *identity) bool {
	// Nothing holds an array that only variables of the function name but what the function makes.
	outermost := other.outermost()
	isApart := current.isLocal && !outermost.made && outermost.isBefore(current)

	return isApart || current.made && (other.isBefore(current) || other.made && other.number != notNumbered)
}

// isBefore reports whether the prover met an object before another one.
func (current *identity) isBefore(other *identity) bool {
	return current.number != notNumbered && current.number < other.number
}

// outermost is the container around an object that no other one is known to hold.
func (current *identity) outermost() *identity {
	outermost := current
	for outermost.parent() != nil {
		outermost = outermost.parent()
	}

	return outermost
}

// contractAt is the type a callee guaranteed for the object in epoch, or nil.
func (current *identity) contractAt(epoch int) *shape {
	return current.contracts[epoch].declared
}

// changedThroughAlias reports whether the object may have been changed, by
// the epoch given, through a reference of analysed code whose type does not
// keep its conditions: the facts its own type promises are not known.
func (current *identity) changedThroughAlias(epoch int) bool {
	return current.aliasedSince != notExposed &&
		(epoch > current.aliasedSince || current.contractAt(epoch) != nil)
}

// stale reports whether the facts of a container are unknown in an epoch: a
// reference without its contract points to it, to a container it was read from
// or to an origin of one of them, and a write or a call came after. Two parts
// of a container can be the same object, so what is exposed for one of them
// holds for all. What a callee guarantees about an origin is said about that
// reference only.
func (current *identity) stale(epoch int) bool {
	return current.reaches(func(reached *identity) bool {
		return reached.exposedSince != notExposed &&
			(epoch > reached.exposedSince || reached.contractAt(epoch) != nil && !current.within(reached))
	})
}

// within reports whether a value is container, or was read from it.
func (current *identity) within(container *identity) bool {
	for around := current; around != nil; around = around.parent() {
		if around == container {
			return true
		}
	}

	return false
}

// parent is the container the value was read from, or nil.
func (current *identity) parent() *identity {
	switch {
	case current.parentObject != nil:
		return current.parentObject.identity
	case current.parentArray != nil:
		return current.parentArray.identity
	default:
		return nil
	}
}

// reaches reports whether holds is true for the object, for a container it was
// read from, or for an origin of one of them.
func (current *identity) reaches(holds func(reached *identity) bool) bool {
	if current.parent() == nil && len(current.origins) == settings.EmptyLength {
		return holds(current)
	}

	search := identitySearch{holds: holds, seen: nil, elements: false}

	return search.finds(current)
}

// identitySearch goes through the containers and the origins of an object. They
// can lead back to it: [box].map((one) => one) has an element whose origin is
// box, and box is read from it.
type identitySearch struct {
	holds func(reached *identity) bool
	seen  []reachedIdentity
	// elements is set when the origins of the elements count for every object
	// that is reached, not only for the containers.
	elements bool
}

// reachedIdentity is an object a search went through, and whether it went to
// the origins of its elements.
type reachedIdentity struct {
	identity *identity
	elements bool
}

func (search *identitySearch) finds(current *identity) bool {
	for isContainer := false; current != nil; current, isContainer = current.parent(), true {
		reached := reachedIdentity{identity: current, elements: isContainer || search.elements}
		if slices.Contains(search.seen, reached) {
			return false
		}

		search.seen = append(search.seen, reached)

		if search.findsAt(reached) {
			return true
		}
	}

	return false
}

// findsAt searches an object and its origins, without its containers.
func (search *identitySearch) findsAt(reached reachedIdentity) bool {
	return search.holds(reached.identity) || slices.ContainsFunc(reached.identity.origins, search.findsOrigin) ||
		reached.elements && slices.ContainsFunc(reached.identity.elementOrigins, search.findsOrigin)
}

func (search *identitySearch) findsOrigin(origin *identity) bool { return search.finds(origin) }

// sources are the origins of an object and of its elements.
func (current *identity) sources() []*identity {
	return slices.Concat(current.origins, current.elementOrigins)
}

// leadsTo reports whether another object is among the containers, the origins
// and the origins of the elements of an object.
func (current *identity) leadsTo(other *identity) bool {
	search := identitySearch{holds: func(reached *identity) bool { return reached == other }, seen: nil, elements: true}

	return search.finds(current)
}

// comesFrom records an origin of an object.
func (current *identity) comesFrom(origin *identity) {
	if current != nil && origin != nil && !origin.leadsTo(current) && !slices.Contains(current.origins, origin) {
		current.origins = append(current.origins, origin)
	}
}

// sharesElements records an array that a new array got elements from.
func (current *identity) sharesElements(origin *identity) {
	if current != nil && origin != nil && !origin.leadsTo(current) &&
		!slices.Contains(current.elementOrigins, origin) {
		current.elementOrigins = append(current.elementOrigins, origin)
	}
}

// adopt records that a value was read from a field of object or from an
// element of array.
func adopt(child value, object *objectValue, array *arrayHandle) {
	var childIdentity *identity

	switch {
	case child.object != nil:
		childIdentity = child.object.identity
	case child.array != nil:
		childIdentity = child.array.identity
	default:
		return
	}

	if childIdentity.parent() != nil {
		return
	}

	childIdentity.parentObject, childIdentity.parentArray = object, array
	if container := childIdentity.parent(); container == nil || container.within(childIdentity) {
		// An object that holds itself: the container already has it as its own
		// container.
		childIdentity.parentObject, childIdentity.parentArray = nil, nil
	}
}

// exposeTo records that a value is stored in a place of a declared type.
// When that type does not keep every condition of the value (a field without
// the contract, any, unknown, a cast), the place is an alias through which
// the value can change without a proof: the facts of the value, of what it
// contains and of the containers it was read from are unknown after the next
// write or call.
// A value a callee borrows whose facts its parameter type gives afterwards
// (lending) is not exposed.
func (prover *prover) exposeTo(declared *shape, stored value) {
	if !prover.exposingUnanalysed && !prover.lending[identityOf(stored)] {
		prover.loosenTo(declared, stored)
	}

	if !prover.lending[identityOf(stored)] {
		prover.exposeKnownTo(declared, stored)
	}

	// An array whose elements are not known has a source, too: [...items].
	if stored.source != nil && !prover.lendingSources[stored.source] {
		prover.exposeSourceTo(declared, stored.source)
	}
}

// exposeKnownTo is exposeTo for an object or an array the prover knows. One of two
// objects has no identity of its own.
func (prover *prover) exposeKnownTo(declared *shape, stored value) {
	switch {
	case stored.object != nil:
		prover.exposeObjectTo(declared, stored.object)
	case stored.array != nil:
		prover.exposeArrayTo(declared, stored.array)
	default:
	}

	if current := identityOf(stored); current != nil {
		prover.exposeHeld(declared, current)
	}
}

// exposeHeld is exposeTo for the unknown values that an object, or a container that it
// was read from, holds: a part that is read can be each of them.
func (prover *prover) exposeHeld(declared *shape, current *identity) {
	for around := current; around != nil; around = around.parent() {
		for _, source := range around.held {
			prover.exposeSourceTo(declared, source)
		}
	}
}

// hold records that an unknown value is stored in an object, and so in every container
// that the object was read from.
func (current *identity) hold(source *shimast.Node) {
	for around := current; around != nil; around = around.parent() {
		if !slices.Contains(around.held, source) {
			around.held = append(around.held, source)
		}
	}
}

// exposeSourceTo is exposeTo for a value the prover does not analyse, such as
// one of two objects a condition chooses: every object it can be, or be a part
// of, is exposed when the declared type allows a write that breaks a condition
// of it, and loosened when that type allows writing what the object has as
// readonly. What a function captured is changed by its code and not through its
// type, and a copy of an object is another one.
func (prover *prover) exposeSourceTo(declared *shape, source *shimast.Node) {
	if prover.analyzer.isCallable(source) || prover.analyzer.makesSeparate(skipOuter(source)) {
		return
	}

	// The type that shows nothing is a new shape at every step.
	exposed := exposedSource{declared: declared, source: source}
	if declared.kind == shapeAnything {
		exposed.declared = nil
	}

	if prover.exposing[exposed] {
		return
	}

	if prover.exposing == nil {
		prover.exposing = map[exposedSource]bool{}

		defer func() { prover.exposing = nil }()
	}

	prover.exposing[exposed] = true
	prover.exposedSources = append(prover.exposedSources, exposedSource{declared: declared, source: source})

	prover.eachName(func(name *followedName) { prover.exposeBehind(declared, source, name) })
}

// exposedSource is an expression whose value the prover does not analyse, and the
// type of a place that it was stored in.
type exposedSource struct {
	declared *shape
	source   *shimast.Node
}

// exposeBehind is exposeSourceTo for the value of one name. Where a condition
// chose the value, each object that it can be has a type of its own.
func (prover *prover) exposeBehind(declared *shape, source *shimast.Node, name *followedName) {
	if name.value.object == nil || name.value.object.merged == nil {
		prover.exposeChosenBehind(declared, source, name)

		return
	}

	for _, choice := range name.value.object.choices() {
		chosen := followedName{
			symbol: name.symbol, field: name.field, value: objectOf(choice), isReceiver: name.isReceiver,
		}
		prover.exposeChosenBehind(declared, source, &chosen)
	}
}

// exposeChosenBehind is exposeBehind for a value that no condition chose.
func (prover *prover) exposeChosenBehind(declared *shape, source *shimast.Node, name *followedName) {
	if prover.writesReadonly(declared, name.value) && prover.canBe(source, name) {
		prover.loosenValue(name.value)
	}

	if prover.breaksThrough(declared, source, name) && prover.canBe(source, name) {
		prover.exposeValue(name.value)
	}
}

// writesReadonly reports whether a reference of type declared allows writing
// what a value has as readonly. Code the prover does not analyse is no such
// reference.
func (prover *prover) writesReadonly(declared *shape, current value) bool {
	own := ownShapeOf(current)

	return !prover.exposingUnanalysed && own != nil && loosens(declared, own, map[shapePair]bool{})
}

// canBe reports whether an expression can give an object that a variable holds,
// or a part of it.
func (reader *groupReader) canBe(source *shimast.Node, symbol *shimast.Symbol) bool {
	group := reader.groupOf(source)

	return group != nil && group.root() == reader.symbolGroup(symbol).root()
}

// canBeReceiver reports whether an expression can give the object that the function is
// called on, or a part of it.
func (reader *groupReader) canBeReceiver(source *shimast.Node) bool {
	group := reader.groupOf(source)

	return group != nil && reader.receiver != nil && group.root() == reader.receiver.root()
}

// breaksThrough reports whether a write through an expression, as a value of
// type declared, can break a condition of the value of a name.
func (prover *prover) breaksThrough(declared *shape, source *shimast.Node, name *followedName) bool {
	own := ownShapeOf(name.value)

	return own != nil && prover.analyzer.breaksInside(declared, own) &&
		!prover.analyzer.readTogether(source, name.symbol) && !prover.reportsGiven(source, name.symbol, own)
}

// breaksInside reports whether a reference of a type to an object anywhere in a
// value allows a write that breaks a condition of the type of the value.
func (analyzer *Analyzer) breaksInside(declared, own *shape) bool {
	return analyzer.canBreak(declared, own) || analyzer.losesUnderKeys(declared, own)
}

// readTogether reports whether an expression reads a name of the pattern that
// declares a variable, and the pattern reads what a call gives: the ownership
// rules know which names of it can be one object (sharesParts).
func (analyzer *Analyzer) readTogether(source *shimast.Node, symbol *shimast.Symbol) bool {
	pattern := patternAround(analyzer.variableRead(source))
	if pattern == nil || pattern != patternAround(symbol) {
		return false
	}

	read := sourceOfPattern(pattern)
	if read == nil {
		return false
	}

	read = skipOuter(read)
	if read.Kind == shimast.KindAwaitExpression {
		read = skipOuter(read.Expression())
	}

	return read.Kind == shimast.KindCallExpression
}

// variableRead is the variable that an expression reads a part of. A constant
// stands for what it is read from.
func (analyzer *Analyzer) variableRead(expression *shimast.Node) *shimast.Symbol {
	for {
		expression = containerRead(expression)
		if expression.Kind != shimast.KindIdentifier {
			return nil
		}

		symbol := analyzer.valueSymbol(expression)

		initializer := constantInitializer(symbol)
		if initializer == nil || within(expression, symbol.ValueDeclaration()) {
			return symbol
		}

		expression = initializer
	}
}

// containerRead is the expression whose value, or a part of it, a chain of
// members reads.
func containerRead(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)
	for isMemberAccess(expression) {
		expression = skipOuter(expression.Expression())
	}

	return expression
}

// constantInitializer is the value a constant is declared with, or nil for a
// name of a pattern and for what is no constant.
func constantInitializer(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration {
		return nil
	}

	return symbol.ValueDeclaration().Initializer()
}

// patternAround is the whole pattern that declares a variable, or nil.
func patternAround(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	var pattern *shimast.Node
	for current := symbol.ValueDeclaration(); current.Kind == shimast.KindBindingElement; current = pattern.Parent {
		pattern = current.Parent
	}

	return pattern
}

func (prover *prover) exposeObjectTo(declared *shape, object *objectValue) {
	for _, choice := range object.choices() {
		prover.exposeOnce(declared, objectOf(choice), func() { prover.exposeChoiceTo(declared, choice) })
	}
}

// exposedObject is an object or an array in a place of a declared type.
type exposedObject struct {
	declared *shape
	visited  visitedValue
}

// exposeOnce exposes an object to a declared type, unless the same walk did so
// before: a literal can name an object twice, and the ways to it double with
// every literal around it.
func (prover *prover) exposeOnce(declared *shape, object value, expose func()) {
	exposed := exposedObject{declared: declared, visited: visitOf(object)}
	if declared.kind == shapeAnything && declared.indexed == nil {
		exposed.declared = nil
	}

	if prover.exposedObjects[exposed] {
		return
	}

	if prover.exposedObjects == nil {
		prover.exposedObjects = map[exposedObject]bool{}

		defer func() { prover.exposedObjects = nil }()
	}

	prover.exposedObjects[exposed] = true

	expose()
}

// exposeChoiceTo is exposeObjectTo for one object.
func (prover *prover) exposeChoiceTo(declared *shape, object *objectValue) {
	prover.exposeHolders(declared, object.identity)

	if object.shape != nil && !prover.analyzer.preserves(declared, object.shape) {
		prover.expose(object.identity)
		prover.exposeObjectParts(object)

		return
	}

	inner, _ := optionalInner(declared)

	for _, literalField := range object.literal {
		fieldShape := anythingShape()
		if found, isField := inner.field(literalField.name); isField && inner.kind == shapeObject {
			fieldShape = found.shape
		}

		prover.heldByWeaker(fieldShape, literalField.value, object.identity)
		prover.exposeTo(fieldShape, literalField.value)
	}
}

func (prover *prover) exposeArrayTo(declared *shape, handle *arrayHandle) {
	prover.exposeOnce(declared, arrayOf(handle), func() { prover.exposeArrayOnceTo(declared, handle) })
}

// exposeArrayOnceTo is exposeArrayTo for an array that the walk did not visit yet.
func (prover *prover) exposeArrayOnceTo(declared *shape, handle *arrayHandle) {
	prover.exposeHolders(declared, handle.identity)

	if handle.element != nil && !prover.analyzer.preserves(declared, arrayShapeOf(handle)) {
		prover.expose(handle.identity)
		prover.exposeArrayParts(handle)

		return
	}

	inner, _ := optionalInner(declared)

	element := anythingShape()
	if inner.kind == shapeArray {
		element = inner.element()
	}

	prover.exposeGivenTo(element, handle)

	for _, part := range handle.snapshot.parts {
		if part.spread == nil {
			prover.heldByWeaker(element, part.value, handle.identity)
			prover.exposeTo(element, part.value)
		} else {
			prover.exposeArrayTo(declared, part.spread)
		}
	}
}

// exposeGivenTo is exposeTo for the elements of an array that a method of an
// array made.
func (prover *prover) exposeGivenTo(declared *shape, handle *arrayHandle) {
	if handle.given != nil && !holdsNoObject(handle.given) && !prover.analyzer.preserves(declared, handle.given) {
		prover.expose(handle.identity)
	}
}

// arrayShapeOf is the array shape of a handle with a declared element.
func arrayShapeOf(handle *arrayHandle) *shape {
	arrayShape := newShape(shapeArray, handle.label, handle.element)
	arrayShape.readonly = !handle.mutable

	return arrayShape
}

// exposeWrittenHolders is exposeHolders for a write through a value. A value that
// the prover does not know can be each of the objects that its expression can
// give.
func (prover *prover) exposeWrittenHolders(written *shimast.Node, object value) {
	switch {
	case object.object != nil && object.object.merged != nil:
		for _, choice := range object.object.choices() {
			prover.exposeWrittenHolders(written, objectOf(choice))
		}
	case identityOf(object) != nil:
		prover.exposeHolders(ownShapeOf(object), identityOf(object))
	case !object.isKnown():
		prover.exposeWrittenUnknown(written)
	default:
	}
}

// askedByObject are the fields whose types the object of a write asks of the stored
// value, where the expression that names it does not show them:
// const b = (a = { price: 1 }) has the type of the literal, and the object that of a.
// The keys are not known without names.
func (prover *prover) askedByObject(written *shimast.Node, object value, names nameSet) []*field {
	if object.object == nil {
		return prover.askedByInstance(written, names)
	}

	if object.object.merged != nil {
		var asked []*field
		for _, choice := range object.object.choices() {
			asked = append(asked, prover.askedByObject(written, objectOf(choice), names)...)
		}

		return asked
	}

	own, given := object.object.shape, object.object.identity
	if own == nil || given == nil || !prover.writesUntyped(written, own) {
		return nil
	}

	asked := prover.analyzer.fieldsAsked(own, names)
	for _, under := range valuesUnder(own, names) {
		asked = append(asked, &field{
			shape: under, name: "", optional: false, readonly: false, private: false, numeric: false,
			method: false, computed: false, inferred: false,
		})
	}

	return asked
}

// askedByInstance is askedByObject for a variable with a new instance of a class.
func (prover *prover) askedByInstance(written *shimast.Node, names nameSet) []*field {
	if written.Kind != shimast.KindIdentifier {
		return nil
	}

	made := prover.state.at(prover.symbolOf(written)).source
	if made == nil || skipOuter(made).Kind != shimast.KindNewExpression {
		return nil
	}

	own := prover.instanceType(skipOuter(made))
	if own == nil || !prover.writesUntyped(written, own) {
		return nil
	}

	return prover.analyzer.fieldsAsked(own, names)
}

// fieldsAsked are the fields with a condition that a key can name, or all of them
// without names.
func (analyzer *Analyzer) fieldsAsked(own *shape, names nameSet) []*field {
	var asked []*field

	inner, _ := optionalInner(own)
	for _, current := range inner.fields {
		if (names == nil || names[current.name]) && analyzer.hasConditions(current.shape) {
			asked = append(asked, current)
		}
	}

	return asked
}

// writesUntyped reports whether a write through an expression can break a condition
// of the type own that its object has, because the expression has a weaker type, or
// that of a literal: const b = (a = { price: 1 }).
func (prover *prover) writesUntyped(written *shimast.Node, own *shape) bool {
	declared := prover.analyzer.writtenType(written)
	if declared == nil {
		declared = prover.analyzer.declaredByType(written)
	}

	return prover.analyzer.breaksInside(declared, own)
}

// declaredByType is TypeScript's type of an expression as its declaration writes it, or a
// shape without checks when that does not show its conditions.
func (analyzer *Analyzer) declaredByType(expression *shimast.Node) *shape {
	if analyzer.showsConditions(expression) {
		declaration := declarationIn(analyzer.checker.GetTypeAtLocation(expression))
		if shown := analyzer.memberOwnerType(declaration); shown != nil {
			return shown
		}
	}

	return anythingShape()
}

// exposeWrittenUnknown is exposeWrittenHolders for a value the prover does not know.
func (prover *prover) exposeWrittenUnknown(written *shimast.Node) {
	declared := prover.analyzer.writtenType(written)
	if declared == nil {
		declared = anythingShape()
	}

	checked := prover.checkedTypes(declared, written)

	prover.eachName(func(name *followedName) {
		if name.isReceiver && isThisItself(written) {
			// A write to this.price is proven against the type of this.
			return
		}

		if prover.writtenBehind(declared, written, name) && !prover.allowsTheSame(declared, written, name) &&
			all(checked, func(one *shape) bool { return prover.writtenBehind(one, written, name) }) {
			prover.exposeValue(name.value)
		}
	})
}

// checkedTypes are the types that a value has to fit each of, when it is written through an
// expression whose annotations do not show its type: the members of the type that
// the plugin infers.
func (prover *prover) checkedTypes(declared *shape, written *shimast.Node) []*shape {
	if declared.kind != shapeAnything {
		return nil
	}

	inferred := prover.objectType(written)
	if inferred == nil {
		return nil
	}

	return flattened(inferred)
}

// allowsTheSame reports whether the annotations do not show what can be written
// through an expression, and TypeScript gives it the type of the name, or of a part of
// it: same(item), where function same<Type>(value: Type): Type.
func (prover *prover) allowsTheSame(declared *shape, written *shimast.Node, name *followedName) bool {
	return declared.kind == shapeAnything && declarationOf(name.symbol) != nil &&
		prover.analyzer.showsConditions(written) &&
		prover.analyzer.typeOccursIn(written, declarationOf(name.symbol))
}

// showsConditions reports whether TypeScript's type of an expression has the
// conditions of its fields in its declaration. An array, and a type with parameters,
// is the same type for number as for an alias of it.
func (analyzer *Analyzer) showsConditions(expression *shimast.Node) bool {
	declaration := declarationIn(analyzer.checker.GetTypeAtLocation(expression))
	if declaration == nil {
		return false
	}

	for around := declaration; around.Kind != shimast.KindSourceFile; around = around.Parent {
		if takesTypes(around) && around.TypeParameters() != nil {
			return false
		}
	}

	return declaration.Kind == shimast.KindInterfaceDeclaration || declaration.Kind == shimast.KindTypeLiteral ||
		isClass(declaration)
}

// takesTypes reports whether a declaration can have type parameters.
func takesTypes(node *shimast.Node) bool {
	return isClass(node) || shimast.IsFunctionLike(node) || node.Kind == shimast.KindInterfaceDeclaration ||
		node.Kind == shimast.KindTypeAliasDeclaration
}

// declarationIn is the declaration of a type, or the first one of an interface that is
// declared in several parts, or nil.
func declarationIn(current *shimchecker.Type) *shimast.Node {
	if current == nil || current.Symbol() == nil {
		return nil
	}

	declarations := current.Symbol().Declarations()
	if len(declarations) == settings.EmptyLength ||
		len(declarations) != singleDeclaration && slices.ContainsFunc(declarations, isNoInterface) {
		return nil
	}

	return declarations[settings.FirstElement]
}

func isNoInterface(declaration *shimast.Node) bool {
	return declaration.Kind != shimast.KindInterfaceDeclaration
}

// otherUnderKeys reports whether a type gives the values under its keys a kind that a
// field of an object does not have: no object has the types Record<string, Item[]>
// and { price: number }.
func otherUnderKeys(keyed, object *shape) bool {
	if keyed.indexed == nil {
		return false
	}

	under, _ := optionalInner(keyed.indexed)

	return showsKind(under) && slices.ContainsFunc(object.fields, func(current *field) bool {
		inner, _ := optionalInner(current.shape)

		return !current.optional && showsKind(inner) && inner.kind != under.kind
	})
}

// showsKind reports whether every value of a type is a scalar, or an object, or an
// array.
func showsKind(declared *shape) bool {
	return declared.kind == shapeScalar || declared.kind == shapeObject || declared.kind == shapeArray
}

// writtenBehind reports whether a write to an object of a type, which an expression
// gives, can break a condition of the value of a name: the object can be that value
// or an object in it. The write changes no object that the written one holds.
func (prover *prover) writtenBehind(declared *shape, written *shimast.Node, name *followedName) bool {
	own := ownShapeOf(name.value)
	if own == nil || !prover.analyzer.hasConditions(own) || prover.analyzer.readTogether(written, name.symbol) {
		return false
	}

	if prover.isWrittenUnion(own, written, name) {
		return false
	}

	inner := prover.analyzer.objectPart(declared)

	names := []*shape{inner}
	if inner.kind == shapeUnion {
		names = inner.members
	}

	relied := prover.analyzer.objectsIn(own)

	return slices.ContainsFunc(names, func(weaker *shape) bool {
		return slices.ContainsFunc(relied, func(part *shape) bool {
			return prover.analyzer.canBreakAs(weaker, part) && !otherUnderKeys(weaker, part)
		})
	}) && prover.canBe(written, name) && !prover.reportsGiven(written, name.symbol, own)
}

// isWrittenUnion reports whether a write goes through a name whose type is a union:
// the value is proven for the field of each of its types.
func (prover *prover) isWrittenUnion(own *shape, written *shimast.Node, name *followedName) bool {
	return own.kind == shapeUnion && name.symbol != nil && prover.symbolOf(skipOuter(written)) == name.symbol
}

// expose marks a container, every container it was read from, and their
// origins. The origins can lead back to it (identitySearch).
func (prover *prover) expose(current *identity) {
	search := identitySearch{holds: func(reached *identity) bool {
		prover.markExposed(reached)

		return false
	}, seen: nil, elements: true}

	search.finds(current)
}

// isExposed reports whether a container is exposed already to code like the one
// the exposure at work is for.
func (prover *prover) isExposed(current *identity) bool {
	return current.exposedSince != notExposed && (current.aliasedSince != notExposed || prover.exposingUnanalysed)
}

// markExposed records the epoch a container is first exposed in, and the
// epoch analysed code first aliases it in.
func (prover *prover) markExposed(current *identity) {
	if !prover.isExposed(current) {
		prover.exposures = append(prover.exposures, exposure{
			object: current, exposedSince: current.exposedSince, aliasedSince: current.aliasedSince,
		})

		if current.exposedSince == notExposed {
			current.exposedSince = prover.epoch
		}

		if current.aliasedSince == notExposed && !prover.exposingUnanalysed {
			current.aliasedSince = prover.epoch
		}
	}

	prover.exposeAround(current)
}

// exposeAround exposes the containers that an exposed object was stored in, but
// for a function of the library, as exposeHolders does.
func (prover *prover) exposeAround(current *identity) {
	if prover.passingToLibrary || len(current.holders) == settings.EmptyLength || prover.exposedAround[current] {
		return
	}

	if prover.exposedAround == nil {
		prover.exposedAround = map[*identity]bool{}

		defer func() { prover.exposedAround = nil }()
	}

	prover.exposedAround[current] = true

	for _, place := range current.holders {
		prover.expose(place.container)
	}
}

// exposeHolders exposes the containers that an object was stored in, when a
// write through a reference of type declared, or of no type for nil, can break a
// condition of the place it has there. The object can have got into them before
// it had a type of its own: const item = { price: 1 }; order.item = item. A
// function of the library that gets the object writes none of them.
func (prover *prover) exposeHolders(declared *shape, current *identity) {
	if prover.passingToLibrary {
		return
	}

	for _, place := range current.holders {
		if declared == nil || !prover.analyzer.preserves(declared, place.declared) {
			prover.expose(place.container)
		}
	}
}

// exposure is an object and since when it was exposed.
type exposure struct {
	object       *identity
	exposedSince int
	aliasedSince int
}

// takeExposuresBack makes every object as exposed as it was before the exposures
// after the first ones, and returns how exposed they were until now: the code of
// else does not run after the code beside it.
func (prover *prover) takeExposuresBack(first int) []exposure {
	taken := make([]exposure, settings.EmptyLength, len(prover.exposures)-first)

	for _, before := range slices.Backward(prover.exposures[first:]) {
		current := before.object
		taken = append(taken, exposure{
			object: current, exposedSince: current.exposedSince, aliasedSince: current.aliasedSince,
		})
		current.exposedSince, current.aliasedSince = before.exposedSince, before.aliasedSince
	}

	return taken
}

// exposeAgain exposes the objects that were exposed on another path, too.
func exposeAgain(taken []exposure) {
	for index := range taken {
		before := &taken[index]
		before.object.exposedSince = earlierEpoch(before.object.exposedSince, before.exposedSince)
		before.object.aliasedSince = earlierEpoch(before.object.aliasedSince, before.aliasedSince)
	}
}

// earlierEpoch is the first of two epochs, each of which can be notExposed.
func earlierEpoch(first, second int) int {
	if first == notExposed || second != notExposed && second < first {
		return second
	}

	return first
}

// exposeValue marks a value and everything known inside it.
func (prover *prover) exposeValue(current value) {
	switch {
	case current.object != nil && current.object.merged != nil:
		for _, choice := range current.object.choices() {
			prover.exposeValue(objectOf(choice))
		}
	case current.object != nil:
		prover.expose(current.object.identity)
		prover.exposeObjectParts(current.object)
	case current.array != nil:
		prover.expose(current.array.identity)
		prover.exposeArrayParts(current.array)
	case current.source != nil:
		prover.exposeSourceTo(anythingShape(), current.source)
	default:
	}
}

// exposeObjectParts marks the fields of an object read or written so far, and
// the objects it can be.
func (prover *prover) exposeObjectParts(object *objectValue) {
	if object.merged != nil {
		for _, choice := range object.choices() {
			prover.exposeNested(objectOf(choice))
		}
	}

	for _, name := range slices.Sorted(maps.Keys(object.cache)) {
		for _, cached := range object.cache[name] {
			prover.exposeNested(cached.value)
		}
	}

	for _, literalField := range object.literal {
		prover.exposeNested(literalField.value)
	}
}

// exposeArrayParts marks the elements of an array read or written so far.
func (prover *prover) exposeArrayParts(handle *arrayHandle) {
	for index := range handle.snapshot.read {
		prover.exposeNested(handle.snapshot.read[index].value)
	}

	for index := range handle.snapshot.parts {
		prover.exposeNested(handle.snapshot.parts[index].held())
	}
}

// exposeNested marks a value inside an exposed container, once.
func (prover *prover) exposeNested(current value) {
	if inside := identityOf(current); inside != nil {
		prover.exposeHeld(anythingShape(), inside)
	}

	switch {
	case current.object == nil && current.array == nil:
		prover.exposeNestedSource(current.source)
	case current.object != nil && !prover.isExposed(current.object.identity):
		prover.expose(current.object.identity)
		prover.exposeObjectParts(current.object)
	case current.array != nil && !prover.isExposed(current.array.identity):
		prover.expose(current.array.identity)
		prover.exposeArrayParts(current.array)
	default:
	}
}

func (prover *prover) exposeNestedSource(source *shimast.Node) {
	if source != nil && prover.analyzer.canBeObject(source) {
		prover.exposeSourceTo(anythingShape(), source)
	}
}

// escape exposes a container bound to a name that a nested function uses
// other than by reading its fields or elements: the function can change it
// through any type whenever it is called.
func (prover *prover) escape(name string, current value) {
	if prover.escaping[name] {
		if known := identityOf(current); known != nil {
			known.captured = true
		}

		prover.exposeUnanalysed(func() { prover.exposeValue(current) })
	}
}

// exposeUnanalysed runs expose, which exposes values to code the prover does
// not analyse: a call it does not analyse, a nested function.
func (prover *prover) exposeUnanalysed(expose func()) {
	previous := prover.exposingUnanalysed
	prover.exposingUnanalysed = true

	expose()

	prover.exposingUnanalysed = previous
}

// preserves reports whether every write a reference of type target allows
// keeps the conditions of a value of type source: each field and element
// with a condition is either readonly in target or has the same condition
// there, and the containers inside keep theirs too. A type that does not
// show a field (object, unknown, a type parameter) does not preserve it,
// because a cast can write it.
func (analyzer *Analyzer) preserves(target, source *shape) bool {
	return target == source || analyzer.preservesShown(target, source) && !analyzer.losesUnderKeys(target, source)
}

// preservesShown is preserves without the values under the keys of a Record or
// an index signature.
func (analyzer *Analyzer) preservesShown(target, source *shape) bool {
	if target == source || !analyzer.hasConditions(source) {
		return true
	}

	if known, found := analyzer.preserved[shapePair{target: target, source: source}]; found {
		return known
	}

	// A pair counts as preserved while it is compared, which ends the comparison of
	// recursive types. When a condition is lost, that can have been wrong.
	var assumed []shapePair

	preserved := analyzer.preservesSeen(target, source, &assumed)
	if !preserved {
		for _, pair := range assumed {
			delete(analyzer.preserved, pair)
		}
	}

	return preserved
}

// shapePair is a target and a source shape preserves compares.
type shapePair struct {
	target *shape
	source *shape
}

// preservesSeen is preservesShown inside of one comparison. What loses a condition does so
// in every comparison, and what loses none here can rest on a pair whose answer is open.
func (analyzer *Analyzer) preservesSeen(target, source *shape, assumed *[]shapePair) bool {
	if target == source || !analyzer.hasConditions(source) {
		return true
	}

	if analyzer.isDecidedAtOnce(target, source) {
		return analyzer.preservesPair(target, source, assumed)
	}

	pair := shapePair{target: target, source: source}

	known, found := analyzer.preserved[pair]
	if !found {
		analyzer.preserved[pair] = true

		known = analyzer.preservesPair(target, source, assumed)
		if known {
			*assumed = append(*assumed, pair)
		} else {
			analyzer.preserved[pair] = false
		}
	}

	return known
}

// isDecidedAtOnce reports whether two types can be compared without a look into the objects
// that their fields hold. A project has many such pairs, so nothing is remembered for them.
func (analyzer *Analyzer) isDecidedAtOnce(target, source *shape) bool {
	if target.kind != shapeObject || source.kind != shapeObject {
		return areScalars(target, source)
	}

	return !slices.ContainsFunc(source.fields, func(relied *field) bool {
		written, found := target.field(relied.name)

		return found && analyzer.hasConditions(relied.shape) && !areScalars(written.shape, relied.shape)
	})
}

func areScalars(first, second *shape) bool {
	return first.kind == shapeScalar && second.kind == shapeScalar
}

func (analyzer *Analyzer) preservesPair(target, source *shape, assumed *[]shapePair) bool {
	targetInner, _ := optionalInner(target)
	sourceInner, _ := optionalInner(source)

	if targetInner.isList() && sourceInner.isList() {
		return analyzer.preservesElements(targetInner, sourceInner, assumed)
	}

	if targetInner.kind != sourceInner.kind {
		return false
	}

	switch sourceInner.kind {
	case shapeObject:
		return analyzer.preservesFields(targetInner, sourceInner, assumed)
	case shapeScalar:
		return sameContract(targetInner, sourceInner)
	default:
		// The same union, tuple, Map or Set can be written in two places.
		return analyzer.identityOf(targetInner) == analyzer.identityOf(sourceInner)
	}
}

// preservesElements reports whether an array or a tuple keeps the condition of
// every element of another one. Each element of an array can be at every place.
func (analyzer *Analyzer) preservesElements(target, source *shape, assumed *[]shapePair) bool {
	if target.kind == source.kind && len(target.members) != len(source.members) {
		return false
	}

	for index := range max(len(target.members), len(source.members)) {
		element := &field{
			shape: target.elementAt(index), name: "", optional: false, readonly: target.readonly,
			private: false, numeric: false, method: false, computed: false, inferred: false,
		}

		held := *element
		held.shape = source.elementAt(index)

		if !analyzer.preservesSlot(element, &held, assumed) {
			return false
		}
	}

	return true
}

// isList reports whether a type is an array or a tuple.
func (current *shape) isList() bool {
	return current.kind == shapeArray || current.kind == shapeTuple
}

// elementAt is the type of an element of an array or a tuple.
func (current *shape) elementAt(index int) *shape {
	if current.kind == shapeArray {
		return current.element()
	}

	return current.members[index]
}

// preservesFields reports whether every field of source with a condition is
// a field of target that keeps it.
func (analyzer *Analyzer) preservesFields(target, source *shape, assumed *[]shapePair) bool {
	for _, sourceField := range source.fields {
		if !analyzer.hasConditions(sourceField.shape) {
			continue
		}

		targetField, found := target.field(sourceField.name)
		if !found || !analyzer.preservesSlot(targetField, sourceField, assumed) {
			return false
		}
	}

	return true
}

// preservesSlot reports whether a field or element slot of target keeps the
// condition of what it holds in source. A readonly slot keeps a number,
// string or boolean, which a reference cannot replace; an object or array in
// a readonly slot can still be changed. A slot that can be written keeps nothing
// when it takes undefined and the one in source does not, because undefined can then be
// written into the object through it.
func (analyzer *Analyzer) preservesSlot(target, source *field, assumed *[]shapePair) bool {
	if inner, _ := optionalInner(source.shape); target.readonly && inner.kind == shapeScalar {
		return true
	}

	if !target.readonly && mayBeMissing(target) && !mayBeMissing(source) {
		return false
	}

	return analyzer.preservesSeen(target.shape, source.shape, assumed)
}

func mayBeMissing(slot *field) bool { return slot.optional || acceptsUndefined(slot.shape) }

// sameContract reports whether two scalar shapes carry the same condition.
func sameContract(target, source *shape) bool {
	return target.contract.Primitive == source.contract.Primitive && target.contract.Label() == source.contract.Label()
}

// assertedType returns the type a type assertion (value as Type, <Type>
// value) gives its expression, or nil for any other node and for as const.
func assertedType(node *shimast.Node) *shimast.Node {
	if node.Kind != shimast.KindAsExpression && node.Kind != shimast.KindTypeAssertionExpression {
		return nil
	}

	asserted := node.Type()
	if asserted == nil || asserted.Kind == shimast.KindTypeReference &&
		asserted.AsTypeReferenceNode().TypeName.Kind == shimast.KindIdentifier &&
		asserted.AsTypeReferenceNode().TypeName.Text() == "const" {
		return nil
	}

	return asserted
}
