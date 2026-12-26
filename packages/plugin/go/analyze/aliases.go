package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// notExposed is the exposure epoch of a container no reference without its
// contract points to.
const notExposed = -2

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
	// contract is the declared type of the parameter a callee borrowed the
	// object as: when the callee returns, in the epoch contractEpoch, the
	// object has that type and nothing else is known about it.
	contract *shape
	// snapshots are what was known about an array in earlier epochs.
	snapshots map[int]*arraySnapshot
	// contractCall names the call whose parameter type contract is.
	contractCall string
	// origins are the objects it can be, hold or be a part of, although it was
	// not read from them: the argument a function returned.
	origins []*identity
	// elementOrigins are the arrays a new array got its elements from. The new
	// array itself is another object.
	elementOrigins []*identity
	contractEpoch  int
	// exposedSince is the epoch in which a reference whose type does not
	// carry the contract started to point to the object, or notExposed.
	exposedSince int
	// loosenedIn is the number of the last walk that loosened the object.
	loosenedIn int
	// aliasedSince is exposedSince when the reference is code the prover
	// analyses (a variable or parameter of a weaker type, a cast, delete),
	// not a call it does not analyse; notExposed otherwise.
	aliasedSince int
	// loose is set when another reference can write what the declared type of
	// the object has as readonly.
	loose bool
	// outer marks a constant declared outside the function: other functions
	// can write it during a call.
	outer bool
}

func newIdentity() *identity {
	return &identity{
		parentObject: nil, parentArray: nil, origins: nil, elementOrigins: nil, contract: nil,
		contractEpoch: noEpoch, contractCall: "", exposedSince: notExposed, loosenedIn: notLoosened,
		aliasedSince: notExposed, loose: false, outer: false, snapshots: map[int]*arraySnapshot{},
	}
}

// contractAt is the type a callee guaranteed for the object in epoch, or nil.
func (current *identity) contractAt(epoch int) *shape {
	if current.contract != nil && current.contractEpoch == epoch {
		return current.contract
	}

	return nil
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

	switch {
	case stored.object != nil && !prover.lending[stored.object.identity]:
		prover.exposeObjectTo(declared, stored.object)
	case stored.array != nil && !prover.lending[stored.array.identity]:
		prover.exposeArrayTo(declared, stored.array)
	case stored.source != nil:
		prover.exposeSourceTo(declared, stored.source)
	default:
	}
}

// exposeSourceTo is exposeTo for a value the prover does not analyse, such as
// one of two objects a condition chooses: every object it can be, or be a part
// of, is exposed when the declared type allows a write that breaks a condition
// of it, and loosened when that type allows writing what the object has as
// readonly. What a function captured is changed by its code and not through its
// type, and a copy of an object is another one.
func (prover *prover) exposeSourceTo(declared *shape, source *shimast.Node) {
	if prover.analyzer.isCallable(source) || prover.analyzer.namesClone(skipOuter(source)) {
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

	for symbol, current := range prover.state.entries() {
		prover.exposeBehind(declared, source, symbol, current)
	}
}

// exposedSource is an expression whose value the prover does not analyse, and the
// type of a place that it was stored in.
type exposedSource struct {
	declared *shape
	source   *shimast.Node
}

// exposeBehind is exposeSourceTo for the value of one variable.
func (prover *prover) exposeBehind(declared *shape, source *shimast.Node, symbol *shimast.Symbol, current value) {
	groups := prover.valueGroups()
	if prover.writesReadonly(declared, current) && groups.canBe(source, symbol) {
		prover.loosenValue(current)
	}

	if prover.breaksThrough(declared, source, symbol, ownShapeOf(current)) && groups.canBe(source, symbol) {
		prover.exposeValue(current)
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

// breaksThrough reports whether a write through an expression, as a value of
// type declared, can break a condition of the value of a variable.
func (prover *prover) breaksThrough(
	declared *shape, source *shimast.Node, symbol *shimast.Symbol, own *shape,
) bool {
	return own != nil && prover.analyzer.breaksInside(declared, own) &&
		!prover.analyzer.readTogether(source, symbol) && !prover.reportsGiven(source, symbol, own)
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
		prover.exposeOnce(declared, choice.identity, func() { prover.exposeChoiceTo(declared, choice) })
	}
}

// exposedObject is an object or an array in a place of a declared type.
type exposedObject struct {
	declared *shape
	object   *identity
}

// exposeOnce exposes an object to a declared type, unless the same walk did so
// before: a literal can name an object twice, and the ways to it double with
// every literal around it.
func (prover *prover) exposeOnce(declared *shape, object *identity, expose func()) {
	exposed := exposedObject{declared: declared, object: object}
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
	prover.exposeOnce(declared, handle.identity, func() { prover.exposeElementsTo(declared, handle) })
}

// exposeElementsTo is exposeArrayTo for an array that the walk did not visit yet.
func (prover *prover) exposeElementsTo(declared *shape, handle *arrayHandle) {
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

// expose marks a container, every container it was read from, and their
// origins. The origins can lead back to it (identitySearch).
func (prover *prover) expose(current *identity) {
	search := identitySearch{holds: func(reached *identity) bool {
		prover.markExposed(reached)

		return false
	}, seen: nil, elements: true}

	search.finds(current)
}

// markExposed records the epoch a container is first exposed in, and the
// epoch analysed code first aliases it in.
func (prover *prover) markExposed(current *identity) {
	if current.exposedSince != notExposed && (current.aliasedSince != notExposed || prover.exposingUnanalysed) {
		return
	}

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
	for _, read := range handle.snapshot.read {
		prover.exposeNested(read.value)
	}

	for index := range handle.snapshot.parts {
		prover.exposeNested(handle.snapshot.parts[index].held())
	}
}

// exposeNested marks a value inside an exposed container, once.
func (prover *prover) exposeNested(current value) {
	switch {
	case current.object != nil && current.object.identity.exposedSince == notExposed:
		prover.expose(current.object.identity)
		prover.exposeObjectParts(current.object)
	case current.array != nil && current.array.identity.exposedSince == notExposed:
		prover.expose(current.array.identity)
		prover.exposeArrayParts(current.array)
	case current.object == nil && current.array == nil && current.source != nil &&
		prover.analyzer.canBeObject(current.source):
		prover.exposeSourceTo(anythingShape(), current.source)
	default:
	}
}

// escape exposes a container bound to a name that a nested function uses
// other than by reading its fields or elements: the function can change it
// through any type whenever it is called.
func (prover *prover) escape(name string, current value) {
	if prover.escaping[name] {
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
	return analyzer.preservesSeen(target, source, map[shapePair]bool{})
}

// shapePair is a target and a source shape preserves compares; seen pairs end
// the comparison of recursive types.
type shapePair struct {
	target *shape
	source *shape
}

func (analyzer *Analyzer) preservesSeen(target, source *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: target, source: source}
	if target == source || !analyzer.hasConditions(source) || seen[pair] {
		return true
	}

	seen[pair] = true
	targetInner, _ := optionalInner(target)
	sourceInner, _ := optionalInner(source)

	if targetInner.kind != sourceInner.kind {
		return false
	}

	switch sourceInner.kind {
	case shapeObject:
		return analyzer.preservesFields(targetInner, sourceInner, seen)
	case shapeArray:
		element := &field{
			shape: targetInner.element(), name: "", optional: false, readonly: targetInner.readonly, method: false,
		}

		return analyzer.preservesSlot(element, sourceInner.element(), seen)
	case shapeScalar:
		return sameContract(targetInner, sourceInner)
	default:
		return false
	}
}

// preservesFields reports whether every field of source with a condition is
// a field of target that keeps it.
func (analyzer *Analyzer) preservesFields(target, source *shape, seen map[shapePair]bool) bool {
	for _, sourceField := range source.fields {
		if !analyzer.hasConditions(sourceField.shape) {
			continue
		}

		targetField, found := target.field(sourceField.name)
		if !found || !analyzer.preservesSlot(targetField, sourceField.shape, seen) {
			return false
		}
	}

	return true
}

// preservesSlot reports whether a field or element slot of target keeps the
// condition of what it holds in source. A readonly slot keeps a number,
// string or boolean, which a reference cannot replace; an object or array in
// a readonly slot can still be changed.
func (analyzer *Analyzer) preservesSlot(target *field, source *shape, seen map[shapePair]bool) bool {
	if inner, _ := optionalInner(source); target.readonly && inner.kind == shapeScalar {
		return true
	}

	return analyzer.preservesSeen(target.shape, source, seen)
}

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
