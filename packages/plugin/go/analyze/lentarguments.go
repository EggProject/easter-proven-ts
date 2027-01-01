package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// separateValues is the advice where two arguments can be one object.
const separateValues = "pass values that do not contain each other"

// lentArgument is an argument of a call, also the receiver of a method, with
// its holders and what the callee does with it.
type lentArgument struct {
	node *shimast.Node
	// declared is the declared type of the parameter, or nil when it is not
	// known.
	declared *shape
	// place is where the argument stands in a call of a function of the project, or nil.
	place *lentPlace
	// parameter names the parameter in messages.
	parameter string
	// into names the place the argument goes to when no parameter does.
	into    string
	holders []*holder
	effect  parameterEffect
	// callback marks a function written as the argument: its holders are what
	// it captures.
	callback bool
	// callbackChanges marks a callback that can change what it captures.
	callbackChanges bool
	// readonly marks a parameter of a deeply readonly type.
	readonly bool
}

// applyCall applies what a callee does to the arguments of a call, and
// records it in a summary.
func (walker *ownershipWalker) applyCall(node *shimast.Node, effects *functionEffects, lent []lentArgument) {
	walker.runs(effects)
	walker.writesMeanwhile(node, effects)
	walker.lentTogether(node, lent)
	walker.changedMeanwhile(node, effects, lent)

	for index := range lent {
		walker.applyEffect(node, &lent[index])
	}
}

// runs records in a summary what a function that is called does besides
// using its arguments.
func (walker *ownershipWalker) runs(effects *functionEffects) {
	if walker.summary == nil {
		return
	}

	walker.summary.unknown = walker.summary.unknown || effects.unknown
	walker.summary.callsBack = walker.summary.callsBack || effects.callsBack

	walker.summary.variables.joins(effects.variables)

	for symbol := range effects.written {
		walker.changedHolders(walker.symbolHolders(symbol), true)
		walker.changedAnywhere(walker.symbolHolders(symbol))
		walker.changedAs(walker.symbolHolders(symbol), walker.analyzer.bindingType(symbol))
	}
}

// writesMeanwhile checks the variables a callee writes besides its arguments.
func (walker *ownershipWalker) writesMeanwhile(node *shimast.Node, effects *functionEffects) {
	if walker.summary != nil || walker.state.started.length == settings.EmptyLength &&
		len(walker.sharedParts) == settings.EmptyLength && walker.finishing == settings.EmptyLength && !walker.lends {
		// Nothing is left that the change of a variable could disturb.
		return
	}

	for _, symbol := range walker.writtenHere(effects) {
		walker.changesLent(node, walker.symbolHolders(symbol), walker.analyzer.bindingType(symbol))
	}
}

// changesLent checks the values a call changes through a type.
func (walker *ownershipWalker) changesLent(node *shimast.Node, holders []*holder, declared *shape) {
	if !walker.isStartedElement(node) {
		walker.disturbsStarted(node, holders)
	}

	walker.changesPending(node, holders, declared)
	walker.breaksLent(node, holders, declared)
}

// changeLent applies the change a callee makes to one argument. A call that was
// started before is disturbed only by a change that changes confirms.
func (walker *ownershipWalker) changeLent(node *shimast.Node, lent *lentArgument) {
	walker.changedHolders(lent.holders, lent.isSeenWriting())
	walker.guessesWrite(lent)

	walker.changedAt(lent.node, lent.holders, lent.effect.places)
	declared := walker.changeType(lent)
	walker.changeOf(lent, declared)

	if walker.changes(lent) && !walker.isStartedElement(node) {
		walker.disturbsStarted(node, lent.holders)
	}

	walker.changesPending(node, lent.holders, declared)
	walker.breaksLentThrough(node, lent, declared)
}

// applyEffect applies what a callee does to one argument.
func (walker *ownershipWalker) applyEffect(node *shimast.Node, lent *lentArgument) {
	if lent.callback {
		return
	}

	if lent.effect.asserted {
		walker.retypes(lent.holders, walker.analyzer.valueAfter(lent.effect))
	}

	if lent.effect.changed && len(lent.holders) > settings.EmptyLength {
		walker.changeLent(node, lent)
	}

	into := lent.into
	if into == "" {
		into = parameterOf(lent.parameter, nodeText(walker.file, calleeOf(node)))
	}

	walker.holdsRepeated(lent, into)

	if lent.effect.thrown {
		walker.throws(walker.leftByCall(lent))
	}

	record := moveRecord{
		at: lent.node, into: into,
		location: walker.analyzer.location(walker.file, lent.node), stores: "", later: false,
		declared: lent.placed(), element: nil, by: nil,
	}

	switch {
	case lent.effect.kept != nil:
		walker.moveLent(node, lent, &record)
	case lent.effect.awaited != nil:
		walker.heldUntilSettled(node, lent, &record)
	default:
	}
}

// moveLent moves an argument to the callee that keeps it, for the holders that lose it.
func (walker *ownershipWalker) moveLent(node *shimast.Node, lent *lentArgument, record *moveRecord) {
	walker.keepLent(lent, lent.effect.kept)

	record.stores = walker.storesAt(lent.effect.kept)
	given := walker.givenAway(lent)
	walker.lentToStranger(node, record, given, lent)
	walker.moveInto(lent.node, given, record, "pass a new object with the same fields")
}

// holdsRepeated reports an argument that a callee can change when it holds one object
// in two parts whose types do not fit each other. into names where it goes. A write to
// another object inside the argument leaves both parts as they are.
func (walker *ownershipWalker) holdsRepeated(lent *lentArgument, into string) {
	if !lent.effect.changed || walker.summary != nil {
		return
	}

	parts := walker.partsOf(lent.node)
	if len(parts) <= singleArgument {
		return
	}

	declared := walker.writtenAs(lent)

	for _, current := range mutableHolders(lent.holders) {
		place := placedValue{
			declared: declared, at: lent.node, from: lent.node, into: into,
			lent: false, written: lent.effect.places,
		}
		if lent.effect.guessed && walker.analyzer.canStrangerBreak(current.shownType()) {
			place.declared = nil
		}

		walker.reportRepeated(current, parts, place)
	}
}

// writtenAs is the type through which a callee can write an argument, also when another
// method runs in its place, or nil when it is not known.
func (walker *ownershipWalker) writtenAs(lent *lentArgument) *shape {
	if lent.place != nil && walker.changesUnderOther(lent) {
		return nil
	}

	return lent.placed()
}

// keepLent records in a summary that a callee keeps an argument.
func (walker *ownershipWalker) keepLent(lent *lentArgument, place *keptPlace) {
	declared := lent.placed()
	if !lent.effect.loosened {
		declared = walker.heldAs(lent)
	}

	walker.keep(lent.holders, lent.node, place, declared)
}

// placed is the type through which the callee, and the place it stores the
// argument at, can write it, or nil when it is not known.
func (lent *lentArgument) placed() *shape {
	if lent.effect.loosened {
		return nil
	}

	return lent.declared
}

// retypes records that the value of these holders gets another type than the
// declared one: by an assertion, instanceof, in, or a type predicate. given is what
// assertedValue answers for the new type.
func (walker *ownershipWalker) retypes(holders []*holder, given *shape) {
	gained := given == walker.analyzer.everyValue

	for _, current := range holders {
		binding := current.ofBinding()
		if gained || binding.retyped == walker.analyzer.everyValue || walker.analyzer.canRely(binding.declared) {
			binding.retyped = walker.analyzer.everyValue
		} else {
			binding.retyped = walker.analyzer.plainValue
		}

		if effect := walker.effectOn(current); effect != nil {
			effect.asserted = true
			effect.gained = effect.gained || gained
		}
	}
}

// storesAt says where a callee stores what it gets.
func (walker *ownershipWalker) storesAt(place *keptPlace) string {
	if place.node == nil {
		return ", which can store it, because its body is not visible"
	}

	if place.unproven {
		return ", which is not proven to let it go: the analysis cannot follow it at " +
			walker.analyzer.location(place.file, place.node)
	}

	return ", which stores it at " + walker.analyzer.location(place.file, place.node)
}

// givenAway are the holders that lose the value of an argument the callee
// stores: the mutable ones. Through a deeply readonly parameter the callee
// cannot change the value, so a holder whose own writes keep every condition
// of the parameter type may go on using it, unless the callee stores the value
// where it can be written.
func (walker *ownershipWalker) givenAway(lent *lentArgument) []*holder {
	return slices.DeleteFunc(mutableHolders(lent.holders), func(current *holder) bool {
		conditional := current.declared == nil || walker.analyzer.hasConditions(current.declared)

		return walker.isLentOnly(lent, current) || lent.readonly && (!lent.isLoosened() || !conditional) &&
			walker.analyzer.keepsConditionsOf(current.declared, current.declared, lent.declared)
	})
}

// isLoosened reports whether the place that keeps an argument can have a type that
// allows a write that the parameter does not.
func (lent *lentArgument) isLoosened() bool {
	return lent.effect.loosened || lent.effect.kept != nil && lent.effect.kept.elsewhere
}

// mutableHolders are the holders through which a value can be written.
func mutableHolders(holders []*holder) []*holder {
	return slices.DeleteFunc(slices.Clone(holders), func(current *holder) bool { return !current.mutable })
}

// heldUntilSettled handles an argument an async callee still uses after its
// first await. A call that is awaited where it is written gives the value back
// before the next statement; until then the caller of this function has to
// leave it alone, too. Any other call holds it.
func (walker *ownershipWalker) heldUntilSettled(node *shimast.Node, lent *lentArgument, record *moveRecord) {
	if walker.settlesHere(node) {
		walker.waitsFor(node, lent)

		return
	}

	walker.keepLent(lent, walker.placeOf(lent.node))

	mutable := slices.DeleteFunc(slices.Clone(lent.holders), func(current *holder) bool { return !current.mutable })
	record.stores = ", which uses it after its await at " +
		walker.analyzer.location(sourceFileOf(lent.effect.awaited), lent.effect.awaited)
	walker.moveInto(lent.node, mutable, record, "await the call where it is written")
}

// waitsFor records what a call that is awaited where it is written still uses
// after its first await.
func (walker *ownershipWalker) waitsFor(node *shimast.Node, lent *lentArgument) {
	for _, current := range lent.holders {
		if effect := walker.effectOn(current); effect != nil && effect.awaited == nil {
			effect.awaited = lent.effect.awaited
		}
	}

	if canAbandon(node, lent.effect.abandoned) {
		walker.abandons(node, lent)
	}

	walker.starts(node, lent)
}

// settlesHere reports whether the promise a call returns is awaited where
// the call is written, also as an element of the array Promise.all or
// Promise.allSettled gets, or is returned: then the caller of this function
// holds it.
func (walker *ownershipWalker) settlesHere(node *shimast.Node) bool {
	return settlesHere(walker.analyzer, node, walker.function)
}

func settlesHere(analyzer *Analyzer, node, function *shimast.Node) bool {
	placed := outerParent(node)

	switch {
	case placed.parent == nil:
		return false
	case placed.parent.Kind == shimast.KindAwaitExpression:
		return true
	case placed.parent.Kind == shimast.KindReturnStatement:
		return functionAround(placed.parent) == function && !leavesThroughFinally(placed.parent)
	case placed.parent.Kind == shimast.KindArrowFunction:
		return placed.parent == function
	case placed.parent.Kind == shimast.KindArrayLiteralExpression:
		return analyzer.settlesInArray(placed.parent, function)
	default:
		return false
	}
}

// settlesInArray reports whether an array of promises is the argument of a
// Promise.all or Promise.allSettled whose own promise settles where it is
// written.
func (analyzer *Analyzer) settlesInArray(array, function *shimast.Node) bool {
	list := outerParent(array)

	return list.parent != nil && analyzer.settlesTogether(list.parent) && settlesHere(analyzer, list.parent, function)
}

// leavesThroughFinally reports whether a finally block runs between a return
// and the end of its function: it runs before the returned promise settles.
func leavesThroughFinally(returned *shimast.Node) bool {
	for current := returned; current.Parent != nil && !shimast.IsFunctionLike(current); current = current.Parent {
		if finallyAfter(current) != nil {
			return true
		}
	}

	return false
}

// finallyAfter is the finally block that runs after a block of a try
// statement, or nil.
func finallyAfter(block *shimast.Node) *shimast.Node {
	if block.Parent.Kind != shimast.KindTryStatement || block.Parent.AsTryStatement().FinallyBlock == block {
		return nil
	}

	return block.Parent.AsTryStatement().FinallyBlock
}

// lentTogether reports two arguments of one call that share a holder when
// the callee can change or store one of them: it would hold the same value
// twice, once mutably.
func (walker *ownershipWalker) lentTogether(node *shimast.Node, lent []lentArgument) {
	calleeName := nodeText(walker.file, calleeOf(node))

	for first := range lent {
		for second := first + singleArgument; second < len(lent); second++ {
			walker.lentPair(calleeName, calleeName, &lent[first], &lent[second])
			walker.returnedPair(node, &lent[first], &lent[second])
		}
	}
}

// changes reports whether a callee can change an argument, or a callback
// written there what it captures.
func (walker *ownershipWalker) changes(lent *lentArgument) bool {
	if lent.callback {
		return lent.callbackChanges
	}

	return lent.isSeenWriting() || lent.effect.guessed && walker.canStrangerChange(lent)
}

// isSeenWriting reports whether a callee can change an argument by what a body or
// the type of the parameter shows.
func (lent *lentArgument) isSeenWriting() bool {
	return lent.effect.written || lent.effect.unseen && !lent.readonly
}

// canStrangerChange reports whether a function nobody can name can change an
// argument. In a summary the caller decides, which knows the type of the value.
func (walker *ownershipWalker) canStrangerChange(lent *lentArgument) bool {
	return walker.summary != nil || lent.declared == nil ||
		slices.ContainsFunc(lent.holders, func(current *holder) bool {
			return walker.analyzer.canStrangerWrite(current.shownType())
		})
}

// guessesWrite records in a summary that a function nobody can name gets an argument.
func (walker *ownershipWalker) guessesWrite(lent *lentArgument) {
	for _, current := range lent.holders {
		if effect := walker.effectOn(current); effect != nil {
			effect.guessed = effect.guessed || lent.effect.guessed
		}
	}
}

// lentPair reports two arguments that share a holder when one of them can be
// changed: together is the function that gets both, calleeName the one whose
// parameters they are.
func (walker *ownershipWalker) lentPair(together, calleeName string, first, second *lentArgument) {
	changing := first
	if !walker.changes(changing) {
		changing = second
	}

	if first.callback && second.callback || !sharesHolder(first.holders, second.holders) {
		return
	}

	if !walker.changes(changing) {
		walker.keptPair(together, calleeName, first, second)

		return
	}

	how := parameterOf(changing.parameter, calleeName) + " can change them"

	switch {
	case changing.callback:
		how = "the function passed as " + how
	case changing.readonly:
		how += ": readonly does not bind the function that is called"
	default:
	}

	walker.report(second.node, diagnostic.SecondHolder,
		walker.passedPair(first, second)+
			together+" together, and "+how,
		separateValues)
}

// keptPair reports two arguments that share a holder when the callee stores one
// of them: it lives on under two types, and one of them allows a write that
// breaks a condition of the other.
func (walker *ownershipWalker) keptPair(together, calleeName string, first, second *lentArgument) {
	kept := first
	if kept.effect.kept == nil {
		kept = second
	}

	if kept.effect.kept == nil || !walker.livesTwice(first, second) {
		return
	}

	walker.report(second.node, diagnostic.SecondHolder,
		walker.passedPair(first, second)+
			together+" together, and "+parameterOf(kept.parameter, calleeName)+" is stored"+
			walker.storesAt(kept.effect.kept)+": the type of one of them allows a write that breaks a condition of "+
			"the other",
		separateValues)
}

// passedPair is how the messages about two arguments begin.
func (walker *ownershipWalker) passedPair(first, second *lentArgument) string {
	return nodeText(walker.file, first.node) + " and " + nodeText(walker.file, second.node) + " are passed to "
}

// livesTwice reports whether two arguments can be one object that the callee
// leaves in two places of which one allows a write that breaks a condition of
// the other.
func (walker *ownershipWalker) livesTwice(first, second *lentArgument) bool {
	return !first.callback && !second.callback && slices.ContainsFunc(first.holders, func(current *holder) bool {
		return current.mutable && slices.Contains(second.holders, current) &&
			!walker.analyzer.canShare(first.placed(), second.placed(), current.shownType())
	})
}

// returnedPair is keptPair for two arguments that the result of the call can
// hold: { first, second } of a function that puts its parameters together.
func (walker *ownershipWalker) returnedPair(node *shimast.Node, first, second *lentArgument) {
	if walker.changes(first) || walker.changes(second) || first.effect.kept != nil || second.effect.kept != nil ||
		!first.effect.returned || !second.effect.returned ||
		!walker.analyzer.holdsReferences(node) || !walker.livesTwice(first, second) {
		return
	}

	walker.report(second.node, diagnostic.SecondHolder,
		walker.passedPair(first, second)+
			nodeText(walker.file, calleeOf(node))+" together, and its result can hold both: the type of one of them "+
			"allows a write that breaks a condition of the other",
		separateValues)
}

// changedMeanwhile reports a variable that is passed to a parameter when code
// that writes the variable can run during the call, and the callee relies on
// what that code can change: a readonly field, or a condition that the type of
// the variable does not keep.
func (walker *ownershipWalker) changedMeanwhile(node *shimast.Node, effects *functionEffects, lent []lentArgument) {
	if walker.summary != nil {
		return
	}

	for index := range lent {
		walker.argumentMeanwhile(node, effects, &lent[index])
	}
}

func (walker *ownershipWalker) argumentMeanwhile(
	node *shimast.Node, effects *functionEffects, argument *lentArgument,
) {
	if argument.callback || argument.declared == nil {
		return
	}

	calleeName := nodeText(walker.file, calleeOf(node))

	for _, current := range argument.holders {
		relied := walker.reliedFrom(argument, current)
		if relied == "" || !walker.analyzer.canChangeDuring(effects, argument, current) {
			continue
		}

		walker.report(argument.node, diagnostic.SecondHolder,
			nodeText(walker.file, argument.node)+" is passed to "+calleeName+", which runs code that can change "+
				current.name+", and "+parameterOf(argument.parameter, calleeName)+relied+reasonSeparator+
				current.reason(),
			"pass a new object with the same fields")
	}
}

// reliedFrom says what a callee relies on in an argument and a write through
// its holder can change, or is empty when there is nothing.
func (walker *ownershipWalker) reliedFrom(argument *lentArgument, current *holder) string {
	written := current.declared
	if written == nil {
		written = anythingShape()
	}

	switch {
	case fixesFields(argument.declared, map[*shape]bool{}):
		return " has a readonly field"
	case walker.analyzer.breaksInside(written, argument.declared):
		return " has a condition that the type of " + current.name + " does not keep"
	default:
		return ""
	}
}

// canChangeDuring reports whether code that writes the variable an argument
// comes from can run during the call: the callee writes it itself, or other
// code can when the variable is declared outside this function.
func (analyzer *Analyzer) canChangeDuring(effects *functionEffects, argument *lentArgument, current *holder) bool {
	if !current.mutable {
		return false
	}

	return analyzer.writes(effects, current.symbol) || current.kind == holderOuter &&
		(effects.callsBack && effects.unknown || argument.effect.awaited != nil)
}

// fixesFields reports whether a type has a readonly field or readonly
// elements: a function relies on them staying as they are during its call.
func fixesFields(declared *shape, seen map[*shape]bool) bool {
	if seen[declared] {
		return false
	}

	seen[declared] = true

	return declared.readonly ||
		slices.ContainsFunc(declared.fields, func(current *field) bool {
			return current.readonly || fixesFields(current.shape, seen)
		}) ||
		slices.ContainsFunc(declared.members, func(member *shape) bool { return fixesFields(member, seen) })
}

// lentTo are the arguments of a call of a function of the project with their
// holders, the receiver of a method first.
func (walker *ownershipWalker) lentTo(
	node, declaration *shimast.Node, effects *functionEffects,
) []lentArgument {
	parameters := argumentParameters(declaration)

	var lent []lentArgument
	if receiver, found := walker.lentReceiver(node, declaration, effects); found {
		lent = append(lent, receiver)
	}

	arguments := argumentsOf(node)
	for index, argument := range arguments {
		position := walker.analyzer.positionOf(arguments, index)

		// An argument without a parameter gets into the function in arguments only.
		if parameter := parameterAt(parameters, position.index); argument != nil && parameter != nil {
			through := walker.lentThrough(argument, parameter, walker.analyzer.atArgument(effects, arguments, index))
			walker.reachesBody(node, position.index, parameter, &through)
			through.reaches(walker.analyzer, walker.analyzer.parametersReached(parameters, arguments, index))

			through.place = &lentPlace{
				parameter: parameter, node: argument, call: node, disturbed: undisturbed(), index: position.index,
			}
			lent = append(lent, through)
		}
	}

	return lent
}

// reachesBody sets the type that the body behind an overload has for an argument
// when it does not keep the conditions of the overload.
func (walker *ownershipWalker) reachesBody(
	call *shimast.Node, index int, resolved *shimast.Node, lent *lentArgument,
) {
	if isMemberAccess(calleeOf(call)) {
		return
	}

	analyzer := walker.analyzer

	function := analyzer.bodyRun(call)
	if function == nil {
		return
	}

	if own := parameterAt(argumentParameters(function), index); !analyzer.keepsParameter(own, resolved) {
		lent.declared, lent.readonly = nil, false

		if own != nil && own.Type() != nil {
			lent.declared, lent.readonly = analyzer.argumentShape(own), analyzer.readonlyParameter(own)
		}
	}
}

// reaches sets what holds for an argument that can go to several parameters:
// each of them has a type of its own.
func (lent *lentArgument) reaches(analyzer *Analyzer, parameters []*shimast.Node) {
	if len(parameters) > singleArgument {
		lent.declared, lent.readonly = nil, all(parameters, analyzer.readonlyParameter)
	}
}

// lentThrough is an argument with its holders that a parameter gets.
func (walker *ownershipWalker) lentThrough(argument, parameter *shimast.Node, effect parameterEffect) lentArgument {
	lent := lentArgument{
		node: argument, declared: nil, parameter: declarationName(parameter), holders: nil, effect: effect,
		callback: false, callbackChanges: false, readonly: walker.analyzer.readonlyParameter(parameter),
		place: nil, into: "",
	}

	isRest := parameter.AsParameterDeclaration().DotDotDotToken != nil

	switch {
	case parameter.Type() == nil:
	case !isRest || isSpread(argument):
		lent.declared = walker.analyzer.shapeOf(parameter.Type())
	default:
		lent.declared = walker.analyzer.elementType(walker.analyzer.shapeOf(parameter.Type()))
		lent.effect.places = effect.places.inElements()
	}

	walker.lentHolders(&lent)

	return lent
}

// argumentsOf are the arguments of a call. The first one of a tagged template
// is nil: it gets the texts between the values, a new array. The one of an
// element are its attributes.
func argumentsOf(node *shimast.Node) []*shimast.Node {
	if isOpening(node) {
		return []*shimast.Node{node.Attributes()}
	}

	if node.Kind != shimast.KindTaggedTemplateExpression {
		return node.Arguments()
	}

	arguments := []*shimast.Node{nil}
	if template := node.AsTaggedTemplateExpression().Template; template.Kind == shimast.KindTemplateExpression {
		arguments = append(arguments, templateValues(template)...)
	}

	return arguments
}

// valuesGiven are the arguments of a call that the program writes: those of a tagged
// template are the values between its texts. Not every call has a list of arguments, so
// code that gets any kind of call asks this function or argumentsOf for them.
func valuesGiven(node *shimast.Node) []*shimast.Node {
	return slices.DeleteFunc(slices.Clone(argumentsOf(node)), func(argument *shimast.Node) bool {
		return argument == nil
	})
}

// parameterOf names a parameter of a callee in messages.
func parameterOf(parameter, calleeName string) string {
	return "parameter " + parameter + " of " + calleeName
}

// lentReceiver is the receiver of a call of a method of the project, lent to
// its this parameter, which is implicit unless the method declares it.
func (walker *ownershipWalker) lentReceiver(
	node, declaration *shimast.Node, effects *functionEffects,
) (lentArgument, bool) {
	callee := calleeOf(node)
	parameter := thisParameterOf(declaration)
	lent := lentArgument{
		node: nil, declared: nil, parameter: thisKeyword, holders: nil, effect: effects.receiver, callback: false,
		callbackChanges: false, readonly: false, place: nil, into: "",
	}

	if node.Kind == shimast.KindNewExpression ||
		callee.Kind != shimast.KindPropertyAccessExpression && callee.Kind != shimast.KindElementAccessExpression ||
		parameter == nil && effects.receiver.escaped == nil && declaration.Kind != shimast.KindMethodDeclaration &&
			declaration.Kind != shimast.KindMethodSignature {
		return lent, false
	}

	lent.node = callee.Expression()
	lent.holders = unionOfHolders(walker.holdersOf(lent.node), walker.declarationHolders(lent.node))

	lent.readonly = !walker.analyzer.isMisled(lent.node) &&
		walker.analyzer.hasReadonlyFields(walker.analyzer.checker.GetTypeAtLocation(lent.node))

	if parameter != nil {
		lent.declared = walker.analyzer.shapeOf(parameter.Type())
		lent.readonly = walker.analyzer.readonlyParameter(parameter)
	}

	return lent, true
}

func isDeclaredMethod(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindMethodSignature || declaration.Kind == shimast.KindMethodDeclaration
}

// lentHolders finds the holders of an argument; a function written as an
// argument holds what it captures, so that a callback and a value it changes
// passed to one call share a holder.
func (walker *ownershipWalker) lentHolders(lent *lentArgument) {
	function := skipOuter(lent.node)

	switch function.Kind {
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
	case shimast.KindSpreadElement:
		lent.holders = walker.spreadOrValueHolders(function)

		return
	default:
		lent.holders = walker.holdersOf(lent.node)

		return
	}

	lent.callback = true

	lent.holders = walker.capturedObjects(function)

	if len(lent.holders) > settings.EmptyLength && walker.summary == nil {
		lent.callbackChanges = walker.changesCaptured(function, lent.holders)
	}
}

// changesCaptured reports whether a nested function can change one of the
// values it captures.
func (walker *ownershipWalker) changesCaptured(function *shimast.Node, captured []*holder) bool {
	effects := walker.analyzer.effectsOf(function)

	return slices.ContainsFunc(captured, func(current *holder) bool {
		// A nested function that writes this is not told apart: it counts.
		return current.symbol == nil || walker.analyzer.writes(effects, current.symbol)
	})
}

// parameterAt is the parameter that gets the argument at index: the rest
// parameter for every argument from its position on.
func parameterAt(parameters []*shimast.Node, index int) *shimast.Node {
	if index < len(parameters) {
		return parameters[index]
	}

	last := len(parameters) - singleArgument
	if last >= settings.FirstElement && parameters[last].AsParameterDeclaration().DotDotDotToken != nil {
		return parameters[last]
	}

	return nil
}

// foreignType reports whether a value of a type belongs to code outside the
// project: a type declared outside it whose type arguments are such types
// too (a DOM node, a Date, a Response), or no object at all. Nothing in the
// project relies on a condition of such a value. A number or a string among
// the type arguments can have a condition, which TypeScript does not show:
// only a promise, which settles once, keeps it.
func (analyzer *Analyzer) foreignType(current *shimchecker.Type) bool {
	known, found := analyzer.foreignTypes[current]
	if !found {
		known = analyzer.newTypeSearch().isForeign(current)
		analyzer.foreignTypes[current] = known
	}

	return known
}

// isForeign searches a type that can refer to itself. A generic type can
// make a new type at every step (type Grow<Value> = Map<string,
// Grow<Value[]>>), so the search has an end (typeSearch), and then the value
// counts as one of the project.
func (search *typeSearch) isForeign(current *shimchecker.Type) bool {
	analyzer := search.analyzer

	switch {
	case current == nil:
		return false
	case search.seen[current]:
		return true
	case search.isEndless():
		return false
	case !analyzer.isReferenceType(current):
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		search.enter(current)

		return all(current.Types(), search.isForeign)
	default:
		search.enter(current)

		return analyzer.namedOutside(current) && !analyzer.hidesCondition(current) &&
			all(analyzer.typeArguments(current), search.isForeign)
	}
}

// hidesCondition reports whether a type argument of a type can be a number or
// a string, whose condition TypeScript does not show.
func (analyzer *Analyzer) hidesCondition(current *shimchecker.Type) bool {
	return current.Symbol().Name() != promiseTypeName &&
		slices.ContainsFunc(analyzer.typeArguments(current), analyzer.canHaveCondition)
}

// namedOutside reports whether a type is a class or an interface declared
// outside the project. A type that TypeScript works out from another one
// (Partial, Record) is none, and Object is the type of every value.
func (analyzer *Analyzer) namedOutside(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsObject == noFlags || analyzer.isArrayLike(current) {
		return false
	}

	named := shimchecker.ObjectFlagsClassOrInterface | shimchecker.ObjectFlagsReference

	return current.ObjectFlags()&named != noFlags && analyzer.declaredOutside(current.Symbol()) &&
		current.Symbol().Name() != objectTypeName
}

// canHaveCondition reports whether a value of a type can be a number or a
// string.
func (analyzer *Analyzer) canHaveCondition(current *shimchecker.Type) bool {
	return current.Flags()&(shimchecker.TypeFlagsNumber|shimchecker.TypeFlagsString) != noFlags ||
		current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags &&
			slices.ContainsFunc(current.Types(), analyzer.canHaveCondition)
}

// outsideClass reports whether every value of a type is an object of a class
// outside the project, or no object. An interface without a class
// (RequestInit) and a class without a method (Error) can be the type of an
// object that the project made, by their structure.
func (analyzer *Analyzer) outsideClass(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case !analyzer.isReferenceType(current):
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return all(current.Types(), analyzer.outsideClass)
	default:
		return analyzer.foreignType(current) && current.Symbol().ValueDeclaration() != nil &&
			slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
				func(property *shimast.Symbol) bool { return property.Flags()&shimast.SymbolFlagsMethod != noFlags })
	}
}

func all[Element any](elements []Element, holds func(element Element) bool) bool {
	return !slices.ContainsFunc(elements, func(element Element) bool { return !holds(element) })
}

func (analyzer *Analyzer) declaredOutside(symbol *shimast.Symbol) bool {
	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return analyzer.isProjectFile(sourceFileOf(declaration))
		})
}

// typeArguments are the type arguments of a generic object type.
func (analyzer *Analyzer) typeArguments(current *shimchecker.Type) []*shimchecker.Type {
	if current.ObjectFlags()&shimchecker.ObjectFlagsReference == noFlags {
		return nil
	}

	return shimchecker.Checker_getTypeArguments(analyzer.checker, current)
}
