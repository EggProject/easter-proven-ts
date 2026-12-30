package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// lentValue is an argument a callee borrows and what the caller knows about
// it after the call: everything it knew (a deeply readonly parameter), or
// the declared type of the parameter (contract), which may not keep the
// argument's own conditions (weaker).
type lentValue struct {
	contract *shape
	value    value
	readonly bool
	weaker   bool
}

// noChange is a lentValue that changes nothing the caller knows.
func noChange(argument value) lentValue {
	return lentValue{contract: nil, value: argument, readonly: false, weaker: false}
}

// lending is what a call does to the objects and arrays it borrows.
// identities are the arguments whose facts the contract gives afterwards:
// passing them to the callee does not expose them.
type lending struct {
	identities map[*identity]bool
	// sources are the arguments whose values are not known and that the callee
	// does not change.
	sources map[*shimast.Node]bool
	// call names the call in messages: "breakPrice(...)".
	call   string
	values []lentValue
	// before is the epoch before the call.
	before int
	// replaced is set when code of the project can stand under the name of the
	// function that the library declares.
	replaced bool
}

// lendsNothing is a call after which the caller knows nothing of the arguments.
func (prover *prover) lendsNothing(callee *shimast.Node, call string) lending {
	return lending{
		identities: map[*identity]bool{}, sources: map[*shimast.Node]bool{}, call: call, values: nil,
		before:   prover.epoch,
		replaced: callee.Kind == shimast.KindIdentifier && !prover.analyzer.namesLibrary(callee),
	}
}

// add records what a call does to one argument.
func (lent *lending) add(current *lentValue) {
	if current.readonly && current.value.source != nil {
		lent.sources[current.value.source] = true
	}

	if current.readonly || current.contract != nil {
		lent.values = append(lent.values, *current)
	}

	lent.keep(current)
}

// keep records an argument whose facts the caller has after the call.
func (lent *lending) keep(current *lentValue) {
	// The contract says nothing about the objects that a literal written in the
	// call holds: they have a type of their own.
	keeps := current.contract != nil && ownShapeOf(current.value) != nil
	if known := identityOf(current.value); known != nil && (current.readonly || keeps) {
		lent.identities[known] = true
	}
}

// lendingOf decides what the caller knows after a call of an analysed
// function about the objects and arrays it passes. An argument the call is
// proven to leave as it is keeps every fact, and an argument it can change has
// the declared type of its parameter, which the callee guarantees when it
// returns (its parameters are proven against their types then). About any
// other argument the caller knows after the call what its own type says. A
// call where a changed parameter gets a value the prover does not know is not
// modelled: the value may be anyone's.
func (prover *prover) lendingOf(
	node, declaration *shimast.Node, effects *functionEffects, arguments []value,
) lending {
	callee := calleeOf(node)
	call := nodeText(prover.file, callee) + "(...)"

	if effects == nil {
		return prover.lendsNothing(callee, call)
	}

	result := prover.lendsNothing(callee, call)
	parameters := argumentParameters(declaration)

	for index, argumentNode := range node.Arguments()[:min(len(arguments), len(node.Arguments()))] {
		if !prover.analyzer.isReference(argumentNode) {
			continue
		}

		position := prover.analyzer.positionOf(node.Arguments(), index)

		lent, modelled := prover.lentAt(&lentPlace{
			parameter: parameterAt(parameters, position.index), node: argumentNode,
			disturbed: prover.disturbedAt(node, effects, position.index), index: position.index, call: node,
		}, arguments[index], effects)
		if position.open || !modelled {
			return prover.lendsNothing(callee, call)
		}

		result.add(&lent)
	}

	return result
}

// disturbedAt is what a call can do to its argument at index until this
// function goes on.
func (prover *prover) disturbedAt(call *shimast.Node, effects *functionEffects, index int) valueDisturbance {
	disturbed := effects.disturbed.at(index)
	disturbed.held = disturbed.held || disturbed.outlasts(prover.analyzer, call, prover.scope)

	return disturbed
}

// lentPlace is an argument of a call of an analysed function.
type lentPlace struct {
	// parameter is the parameter that gets it, or nil.
	parameter *shimast.Node
	node      *shimast.Node
	call      *shimast.Node
	disturbed valueDisturbance
	index     int
}

// unknownLent is what a call does to an argument it cannot lend: nothing, as far as is
// known, when the call leaves a value that the prover does not know as it is.
func (prover *prover) unknownLent(place *lentPlace, argument value, effects *functionEffects) lentValue {
	unchanged := noChange(argument)
	unchanged.readonly = !argument.isKnown() && !place.disturbed.changed && !isSpread(place.node) &&
		prover.untouched(place, argument, &effects.disturbed)

	return unchanged
}

// lentAt is what a call does to one argument, and false when the call cannot
// be modelled: a parameter the callee changes gets a value the prover does not
// know.
func (prover *prover) lentAt(place *lentPlace, argument value, effects *functionEffects) (lentValue, bool) {
	disturbed := place.disturbed

	if place.parameter == nil {
		return noChange(unknownValue()), true
	}

	prover.holdValue(argument, disturbed)

	switch {
	case !lendable(argument, place.node, place.parameter):
		prover.obligateUnknownLent(place, argument)

		return prover.unknownLent(place, argument, effects), !disturbed.changed
	case disturbed.changed && disturbed.held && !effects.at(place.index).changed:
		return noChange(argument), true
	case disturbed.changed:
		return prover.changedLent(place, argument), true
	case !prover.untouched(place, argument, &effects.disturbed):
		return noChange(argument), true
	default:
		return lentValue{contract: nil, value: argument, readonly: true, weaker: false}, true
	}
}

// obligateUnknownLent leaves a call undecided that changes an object the prover
// does not know, because the function captured it, under a type that does not
// keep its conditions: the function around relies on them.
func (prover *prover) obligateUnknownLent(lent *lentPlace, argument value) {
	if !lent.disturbed.changed || argument.isKnown() {
		return
	}

	if group := prover.valueGroups().groupOf(lent.node); group == nil || !group.root().outside {
		return
	}

	prover.obligateAfter(lent, prover.analyzer.writtenType(lent.node), "a value the prover does not analyse, which")
}

// obligateChanged leaves a call undecided that changes an object under a type that does not keep
// the conditions of its own type: another name of the object relies on them. What the function
// borrowed is proven where it returns (obligateBorrowedAtExit), so a later write can repair it.
func (prover *prover) obligateChanged(lent *lentPlace, argument value) {
	if !prover.isOfBorrowed(argument) {
		prover.obligateAfter(lent, ownShapeOf(argument), "an object that")
	}
}

// isOfBorrowed reports whether an object can be a borrowed one or a part of it.
func (prover *prover) isOfBorrowed(argument value) bool {
	search := identitySearch{holds: func(reached *identity) bool {
		return slices.ContainsFunc(prover.borrowed, func(borrowed borrowedValue) bool {
			return identityOf(borrowed.value) == reached
		})
	}, seen: nil, elements: true}

	return search.finds(identityOf(argument))
}

// obligateAfter records that an argument has to have the conditions of its own type after a call
// that changes it under a type without them.
func (prover *prover) obligateAfter(lent *lentPlace, own *shape, changed string) {
	if own == nil || lent.parameter.Type() == nil || prover.analyzer.isOpen(lent.parameter.Type()) ||
		prover.analyzer.preserves(prover.analyzer.argumentShape(lent.parameter), own) {
		return
	}

	text, call := nodeText(prover.file, lent.node), nodeText(prover.file, calleeOf(lent.call))

	where := place{
		node:      lent.node,
		target:    target("argument "+text, " after "+call, "leaves "+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}

	prover.obligateUnknown(own, where, text+" ("+changed+" "+
		call+" changes through a type without its conditions)")
}

// changedLent is what a call that changes an argument does to it.
func (prover *prover) changedLent(place *lentPlace, argument value) lentValue {
	if prover.analyzer.changesUnderWeakerType(place) {
		prover.exposeValue(argument)

		return noChange(argument)
	}

	prover.obligateChanged(place, argument)

	contract, weaker := prover.parameterContract(place.parameter, argument)

	return lentValue{contract: contract, value: argument, readonly: false, weaker: weaker}
}

// changesUnderWeakerType reports whether a function that can be in the place
// of the member a call names changes the argument under a type that does not
// keep the conditions of the parameter TypeScript resolves. TypeScript lets a
// method take the place of another one whose parameter has more conditions, so
// the type of the resolved parameter is no promise of the other one.
func (analyzer *Analyzer) changesUnderWeakerType(place *lentPlace) bool {
	return analyzer.canCall(place.call, func(function *shimast.Node) bool {
		return analyzer.isWeakerChange(place, function)
	})
}

// isWeakerChange is changesUnderWeakerType for one function.
func (analyzer *Analyzer) isWeakerChange(place *lentPlace, function *shimast.Node) bool {
	return analyzer.effectsOf(function).disturbed.at(place.index).changed &&
		!analyzer.keepsParameter(parameterAt(argumentParameters(function), place.index), place.parameter) &&
		!analyzer.keepsBehindOverload(place, function)
}

// keepsBehindOverload reports whether the body behind an overload keeps the conditions of
// an argument that the overload asks for. The other types that the body takes are not asked:
// the argument is none of them.
func (analyzer *Analyzer) keepsBehindOverload(place *lentPlace, function *shimast.Node) bool {
	parameter := parameterAt(argumentParameters(function), place.index)
	if isMemberAccess(calleeOf(place.call)) || parameter == nil || parameter.Type() == nil ||
		place.parameter.Type() == nil {
		return false
	}

	resolved := analyzer.argumentShape(place.parameter)

	return analyzer.keepsConditionsOf(resolved, analyzer.argumentShape(parameter), resolved)
}

// canCall reports whether a function that can be in the place of the member a
// call names has a property, or the one with the body behind the overloads of a
// function or of a constructor.
func (analyzer *Analyzer) canCall(call *shimast.Node, holds func(function *shimast.Node) bool) bool {
	callee := calleeOf(call)
	if !isMemberAccess(callee) {
		function := analyzer.bodyRun(call)

		return function != nil && holds(function)
	}

	name, known := analyzer.accessedName(callee)

	return known && slices.ContainsFunc(
		analyzer.calledUnder(name, callee),
		func(member memberFunction) bool { return member.declaration != nil && holds(member.declaration) })
}

// bodyRun is the function or the constructor whose body a call runs when its callee
// always stands for one, or nil. TypeScript resolves the call to an overload, which
// can ask for more than the body does.
func (analyzer *Analyzer) bodyRun(call *shimast.Node) *shimast.Node {
	made := analyzer.constructionOf(call)
	if made == nil {
		return analyzer.functionValue(calleeOf(call))
	}

	if last := len(made.runs) - singleArgument; len(made.runs) >= singleArgument && !isClass(made.runs[last]) {
		return made.runs[last]
	}

	return nil
}

// exposeReceiver exposes, before a call, an object whose method can change it
// through a this parameter with a type that does not keep its conditions.
func (prover *prover) exposeReceiver(call *shimast.Node, effects *functionEffects, receiver value) {
	if effects == nil || receiver.object == nil && receiver.array == nil {
		return
	}

	analyzer, own := prover.analyzer, ownShapeOf(receiver)

	if analyzer.canCall(call, func(function *shimast.Node) bool {
		parameter := thisParameterOf(function)

		return parameter != nil && analyzer.effectsOf(function).disturbed.receiver.changed &&
			(own == nil || !analyzer.preserves(analyzer.argumentShape(parameter), own))
	}) {
		prover.exposeValue(receiver)
	}
}

// keepsParameter reports whether a parameter of one function keeps the
// conditions of the parameter of another one.
func (analyzer *Analyzer) keepsParameter(parameter, resolved *shimast.Node) bool {
	if parameter == resolved {
		return true
	}

	if parameter == nil || parameter.Type() == nil || resolved.Type() == nil {
		return false
	}

	return analyzer.preserves(analyzer.argumentShape(parameter), analyzer.argumentShape(resolved))
}

// argumentShape is the shape a parameter gives one argument.
func (analyzer *Analyzer) argumentShape(parameter *shimast.Node) *shape {
	declared, _ := optionalInner(analyzer.shapeOf(parameter.Type()))
	if parameter.AsParameterDeclaration().DotDotDotToken != nil && declared.kind == shapeArray {
		return declared.element()
	}

	return declared
}

// holdValue records that another reference to an argument exists after a call
// that holds it.
func (prover *prover) holdValue(argument value, disturbed valueDisturbance) {
	if !disturbed.held {
		return
	}

	prover.loosenValue(argument)

	if disturbed.asserted {
		prover.exposeValue(argument)
	}
}

// untouched reports whether a call that does not change an argument through
// its parameter is proven not to reach it another way: through the receiver or
// another argument it changes, or through a reference that code outside this
// function has.
func (prover *prover) untouched(place *lentPlace, argument value, disturbed *disturbance) bool {
	if disturbed.changesNothing() {
		return true
	}

	if isOuter(argument) {
		return false
	}

	groups := prover.valueGroups()
	group := groups.groupOf(place.node).root()
	alone := group.heldAlone()

	if disturbed.others && (!alone || groups.runsInScope(place.call)) {
		return false
	}

	return all(groups.changedBy(place.call, disturbed), func(changed *valueGroup) bool {
		return changed != group && (alone || changed.heldAlone())
	})
}

// valueGroups are the groups of the values of the function being proven, read
// when the first call asks for them.
func (prover *prover) valueGroups() *groupReader {
	if prover.groups == nil {
		prover.groups = prover.analyzer.groupsOf(prover.scope)
	}

	return prover.groups
}

// isOuter reports whether a value is a constant declared outside the
// function, a part of one, or an array with elements of one.
func isOuter(argument value) bool {
	current := identityOf(argument)

	return current != nil && current.hasOuter()
}

func (current *identity) hasOuter() bool {
	search := identitySearch{holds: func(reached *identity) bool { return reached.outer }, seen: nil, elements: true}

	return search.finds(current)
}

// lendable reports whether an argument is an object or an array the prover
// knows, passed to one parameter.
func lendable(argument value, argumentNode, parameter *shimast.Node) bool {
	return (argument.object != nil || argument.array != nil) && argumentNode.Kind != shimast.KindSpreadElement &&
		parameter.AsParameterDeclaration().DotDotDotToken == nil
}

// parameterContract is the declared type a changed parameter gives its
// argument after the call, and whether it does not keep the argument's own
// conditions; nil when the argument keeps what the prover knew without
// ownership: the types do not match, or a weaker type would have to reach the
// container it was read from.
func (prover *prover) parameterContract(parameter *shimast.Node, argument value) (*shape, bool) {
	current := identityOf(argument)
	if current == nil || parameter.Type() == nil {
		return nil, false
	}

	declared, _ := optionalInner(prover.analyzer.shapeOf(parameter.Type()))
	if !sameKind(argument, declared) {
		return nil, false
	}

	own := ownShapeOf(argument)
	weaker := own != nil && !prover.analyzer.preserves(declared, own)

	prover.loosenTo(declared, argument)

	if weaker && (current.parentObject != nil || current.parentArray != nil) {
		// The container it was read from would read it again with its own
		// type: the argument is exposed instead, as without ownership.
		return nil, false
	}

	return declared, weaker
}

// sameKind reports whether a value is an object of an object type or an
// array of an array type.
func sameKind(argument value, declared *shape) bool {
	return argument.object != nil && declared.kind == shapeObject ||
		argument.array != nil && declared.kind == shapeArray
}

// identityOf is the identity of an object or array value, or nil for any
// other value and for one of two objects chosen by a condition.
func identityOf(current value) *identity {
	switch {
	case current.object != nil && current.object.merged == nil:
		return current.object.identity
	case current.array != nil:
		return current.array.identity
	default:
		return nil
	}
}

// ownShapeOf is the declared type an object or array value has, or nil for
// a literal, and for one of several objects without a common type.
func ownShapeOf(current value) *shape {
	switch {
	case current.object != nil && current.object.merged != nil:
		return commonShape(current.object.choices())
	case current.object != nil:
		return current.object.shape
	case current.array != nil && current.array.element != nil:
		return arrayShapeOf(current.array)
	case current.array != nil && current.array.given != nil && !holdsNoObject(current.array.given):
		return newShape(shapeArray, current.array.label, current.array.given)
	default:
		return nil
	}
}

// commonShape is the declared type that all objects have, or nil.
func commonShape(objects []*objectValue) *shape {
	common := objects[settings.FirstElement].shape

	if slices.ContainsFunc(objects, func(object *objectValue) bool { return object.shape != common }) {
		return nil
	}

	return common
}

// exposeLentParts exposes, before a call, what is known inside the values it
// changes through a weaker type, and the values that share an object with them.
func (prover *prover) exposeLentParts(lent lending) {
	for _, current := range lent.values {
		if current.weaker {
			for _, origin := range identityOf(current.value).sources() {
				prover.expose(origin)
			}

			prover.exposeObjectOrArrayParts(current.value)
			prover.exposeHeld(current.contract, identityOf(current.value))
		}
	}
}

// lend applies what a call did to the values it borrowed, in the epoch
// after the call.
func (prover *prover) lend(lent lending) {
	for _, current := range lent.values {
		if current.readonly {
			prover.renew(current.value, lent.before, map[*identity]bool{})

			continue
		}

		lentIdentity := identityOf(current.value)
		if current.weaker {
			prover.expose(lentIdentity)
		}

		lentIdentity.contract, lentIdentity.contractEpoch, lentIdentity.contractCall = current.contract, prover.epoch,
			lent.call

		if current.value.object != nil {
			current.value.object.forgetAfter(lent.before)
		}
	}
}

// exposeObjectOrArrayParts exposes what is known inside an object or array.
func (prover *prover) exposeObjectOrArrayParts(current value) {
	if current.object != nil {
		prover.exposeObjectParts(current.object)
	} else {
		prover.exposeArrayParts(current.array)
	}
}

// renew keeps everything known about a value in epoch before, and inside
// it, in the current epoch: a readonly borrow did not change it.
func (prover *prover) renew(current value, before int, seen map[*identity]bool) {
	switch {
	case current.object != nil:
		prover.renewObject(current.object, before, seen)
	case current.array != nil:
		prover.renewArray(current.array, before, seen)
	default:
	}
}

func (prover *prover) renewObject(object *objectValue, before int, seen map[*identity]bool) {
	if object.merged != nil {
		for _, choice := range object.choices() {
			prover.renewObject(choice, before, seen)
		}

		return
	}

	if seen[object.identity] {
		return
	}

	seen[object.identity] = true

	if object.isLiteral && object.epoch == before {
		object.epoch = prover.epoch
	}

	prover.renewFields(object, before, seen)
}

// renewFields keeps the fields of an object read or written in epoch before.
func (prover *prover) renewFields(object *objectValue, before int, seen map[*identity]bool) {
	for _, fields := range object.cache {
		prover.renewCached(fields, before, seen)
	}

	for _, literalField := range object.literal {
		prover.renew(literalField.value, before, seen)
	}
}

func (prover *prover) renewCached(fields []cachedField, before int, seen map[*identity]bool) {
	for index := range fields {
		if cached := &fields[index]; cached.known.holds(before) {
			cached.known.last = max(cached.known.last, prover.epoch)
			prover.renew(cached.value, before, seen)
		}
	}
}

func (prover *prover) renewArray(handle *arrayHandle, before int, seen map[*identity]bool) {
	if seen[handle.identity] {
		return
	}

	seen[handle.identity] = true

	if handle.epoch == before {
		handle.identity.snapshots[before] = handle.snapshot
		handle.epoch = prover.epoch
	}

	prover.renewElements(handle.snapshot, before, seen)
}

// renewElements keeps the elements known in a snapshot. An array literal holds
// the elements its spread arrays had when it was made, not those arrays.
func (prover *prover) renewElements(snapshot *arraySnapshot, before int, seen map[*identity]bool) {
	for _, read := range snapshot.read {
		prover.renew(read.value, before, seen)
	}

	for _, element := range snapshot.indexed {
		prover.renew(element, before, seen)
	}

	for index := range snapshot.parts {
		part := &snapshot.parts[index]
		if part.spread != nil {
			prover.renewElements(part.spread.knownAt(part.epoch), before, seen)
		} else {
			prover.renew(part.value, before, seen)
		}
	}
}

// borrowedValue is a parameter, or a constant of a module, whose value is an
// object or an array: other code relies on its declared type.
type borrowedValue struct {
	declared *shape
	// name names it in messages: "parameter item", "variable shared".
	name  string
	value value
}

// obligateBorrowedAtExit records, where the function returns, that every
// borrowed value changed through a reference of a type without its
// conditions (a weaker variable, a cast, a callee's weaker parameter) has
// its declared type again: the caller's facts after the call come from it.
func (prover *prover) obligateBorrowedAtExit(node *shimast.Node) {
	prover.obligateBorrowedAt(node, diagnostic.WhenItReturns)
}

// obligateBorrowedAt is obligateBorrowedAtExit where other code runs: when
// the function returns or throws, at an await or a yield (when, the end of
// the obligation's text, says which).
func (prover *prover) obligateBorrowedAt(node *shimast.Node, when string) {
	for index := range prover.borrowed {
		prover.obligateBorrowed(&prover.borrowed[index], node, when)
	}
}

// obligateBorrowedBefore records before a call that every borrowed value
// other code can see during it, or after an exception it ends with, has its
// declared type.
func (prover *prover) obligateBorrowedBefore(node *shimast.Node, effects *functionEffects) {
	prover.obligateBorrowedDuring(node, nodeText(prover.file, calleeOf(node)), effects)
}

// obligateBorrowedDuring does the same for any code called.
func (prover *prover) obligateBorrowedDuring(node *shimast.Node, called string, effects *functionEffects) {
	disturbed := anyDisturbance()
	if effects != nil {
		disturbed = effects.disturbed
	}

	if !disturbed.throws && disturbed.changesNothing() {
		return
	}

	for index := range prover.borrowed {
		borrowed := &prover.borrowed[index]
		if isOuter(borrowed.value) || disturbed.throws || disturbed.others {
			prover.obligateBorrowed(borrowed, node, diagnostic.WhenItCalls(called))
		}
	}
}

func (prover *prover) obligateBorrowed(borrowed *borrowedValue, node *shimast.Node, when string) {
	current := identityOf(borrowed.value)
	if current == nil || !current.changedThroughAlias(prover.epoch) {
		return
	}

	_, name, _ := strings.Cut(borrowed.name, " ")

	prover.obligateShape(borrowed.declared, borrowed.value, place{
		node:      node,
		target:    target(borrowed.name, when, "leaves "+name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	})
}

// trustedValue is a constant declared outside the function: a value of its
// declared type where nothing else can have changed it, an unanalysed value
// otherwise.
func (prover *prover) trustedValue(identifier *shimast.Node, symbol *shimast.Symbol) value {
	symbol = prover.analyzer.withoutAlias(symbol)
	name := identifier.Text()

	if !prover.analyzer.trustedConstant(symbol) {
		return prover.opaqueOf(identifier, name+" (declared outside this function)")
	}

	declared := prover.analyzer.shapeOf(symbol.ValueDeclaration().Type())
	trusted := prover.assumeFresh(declared, name, identifier)

	if known := identityOf(trusted); known != nil {
		known.outer, known.loose = true, true
	}

	prover.escape(name, trusted)
	prover.recordBorrowed("variable "+name, declared, trusted)

	return trusted
}
