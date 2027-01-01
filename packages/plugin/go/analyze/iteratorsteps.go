package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A generator runs when somebody steps through its iterator, not when it is called. No name
// shows it there: for (const value of values) can run the body of every generator of the
// project. So all of them count for a value that can be such an iterator, as every function
// under a name counts for the name (named). What a step changes is what the generator got when
// it was called, or found around it, and the code that steps cannot say which object that is.
//
// Other code decides what some iterators do: a callback that map of Iterator.prototype runs at
// each step, and what a package gives. Their types are collected (collectHiddenRunner), because
// TypeScript compares types by their structure: such an object can stand behind every type that
// it fits, also one that the project declares.

// disposeSymbol and asyncDisposeSymbol are the members that using runs at the end of a block.
const (
	disposeSymbol      = symbolNameSign + "dispose"
	asyncDisposeSymbol = symbolNameSign + "asyncDispose"
)

// steppedDisturbance is what a step of a generator does not leave as it is, for the code that steps.
func steppedDisturbance(effects *functionEffects) disturbance {
	// A caller that runs at a yield is the code that steps: its writes are read where they stand.
	called := effects.byLibrary
	result := noDisturbance()
	result.throws = called.throws
	result.closes = called.closes
	// What a function does that the generator got is in no other part.
	result.others = !called.changesNothing() || called.hands || called.closes
	result.receiver.changed = result.others

	return result
}

// disturbedByGenerators is what a step of an iterator does that can be of any generator of the project.
func (analyzer *Analyzer) disturbedByGenerators() disturbance {
	return analyzer.disturbanceByName(memberKey{name: anyName, kind: generatorMember})
}

// disturbedByUnknownIterator is what stepping through values does whose types show no iterator
// of the library: it can run each iterator and each generator of the project.
func (analyzer *Analyzer) disturbedByUnknownIterator(values []*shimast.Node) disturbance {
	if slices.ContainsFunc(values, func(value *shimast.Node) bool {
		return analyzer.hidesRunner(value, iteratorNames())
	}) {
		return anyDisturbance()
	}

	named := analyzer.disturbedByIterator(values)
	generated := analyzer.disturbedByGenerators()

	return named.joined(&generated)
}

// hidesRunner reports whether a value can be an object with a member under one of the names whose
// code is not known.
func (analyzer *Analyzer) hidesRunner(value *shimast.Node, names []string) bool {
	if analyzer.madeByGenerator(value) != nil {
		return false
	}

	receiver, index := analyzer.checker.GetTypeAtLocation(value), analyzer.memberIndex()
	if hidesObject(receiver) || index.hidesRunners || index.sends && index.bringsAll {
		return true
	}

	return slices.ContainsFunc(index.runners, func(owner *shimchecker.Type) bool {
		return hasMemberAmong(analyzer, owner, names) && analyzer.fits(owner, receiver)
	}) || index.sends && analyzer.standsForRunner(receiver, names)
}

// hidesAnyRunner is hidesRunner for a value that shows no type.
func (analyzer *Analyzer) hidesAnyRunner() bool {
	index := analyzer.memberIndex()

	return index.hidesRunners || len(index.runners) > settings.EmptyLength || index.sends &&
		(index.bringsAll || index.bringsUnknown || len(index.searched) > settings.EmptyLength)
}

// standsForRunner reports whether a value of a type can be such an object that code outside the
// project gave.
func (analyzer *Analyzer) standsForRunner(receiver *shimchecker.Type, names []string) bool {
	for owner := range analyzer.memberIndex().searched {
		if hasMemberAmong(analyzer, owner, names) && !analyzer.iteratesOutside(owner) &&
			analyzer.fits(owner, receiver) {
			return true
		}
	}

	return false
}

// hasMemberAmong reports whether a type has a member under one of the names of symbols.
func hasMemberAmong(analyzer *Analyzer, owner *shimchecker.Type, names []string) bool {
	return memberAmong(analyzer, owner, names) != nil
}

// memberAmong is the member of a type under one of the names of symbols, or nil.
func memberAmong(analyzer *Analyzer, owner *shimchecker.Type, names []string) *shimast.Symbol {
	for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, owner) {
		if slices.ContainsFunc(names, func(name string) bool {
			symbol, _ := strings.CutPrefix(name, symbolNameSign)

			return strings.HasPrefix(member.Name(), symbolNamePrefix+"@"+symbol+"@")
		}) {
			return member
		}
	}

	return nil
}

// collectInheritedDisposal records a class of the project that has what using runs from a class
// outside of it. Iterator.prototype runs return of the class there, whose name is known
// (https://tc39.es/proposal-explicit-resource-management/#sec-%25iteratorprototype%25-@@dispose),
// and a DisposableStack the functions that it got.
func (analyzer *Analyzer) collectInheritedDisposal(class *shimast.Node) {
	index, made := analyzer.effects.members, analyzer.typeOfOwner(class)

	disposing := memberAmong(analyzer, made, disposingNames())
	if disposing == nil || analyzer.isProjectFile(sourceFileOf(declarationOf(disposing))) {
		return
	}

	if inStandardLibrary(disposing) && hasMemberAmong(analyzer, made, iteratorNames()) {
		index.iterators = append(index.iterators, made)
	} else {
		index.runners = append(index.runners, made)
	}
}

// closesOwnIterator reports whether a value of a type can be an iterator of the project that has
// Symbol.dispose of Iterator.prototype.
func (analyzer *Analyzer) closesOwnIterator(receiver *shimchecker.Type) bool {
	index := analyzer.memberIndex()

	return index.moves || slices.ContainsFunc(index.iterators, func(owner *shimchecker.Type) bool {
		return analyzer.fits(owner, receiver)
	})
}

// closingEffects are the effects of what the end of a block runs for the value of a using declaration
// under a name: also return of an iterator of the project (closesOwnIterator).
func (analyzer *Analyzer) closingEffects(name *shimast.Node) []*functionEffects {
	effects, receiver := analyzer.disposalEffects(name), analyzer.checker.GetTypeAtLocation(name)
	if !analyzer.closesOwnIterator(receiver) {
		return effects
	}

	return append(effects, analyzer.effectsUnder(receiver, []string{returnMember})...)
}

// ownSteps are the effects of the functions of the project that a method of Iterator.prototype runs
// on a value which can be an iterator of the project: values.take(1). What a method of the library
// gave steps through the value of the call before it, which counts there, and the iterator of a
// generator is no such one.
func (analyzer *Analyzer) ownSteps(iterator *shimast.Node) []*functionEffects {
	made, receiver := skipOuter(iterator), analyzer.checker.GetTypeAtLocation(iterator)
	if made.Kind == shimast.KindCallExpression && analyzer.declaredInStandardLibrary(made) ||
		analyzer.madeByGenerator(iterator) != nil || !analyzer.closesOwnIterator(receiver) {
		return nil
	}

	return analyzer.effectsUnder(receiver, nextNames())
}

// closesGenerator reports whether the end of a block can go on with a generator that changes what
// it got, for the value of a using declaration under a name. What new makes is no generator.
func (analyzer *Analyzer) closesGenerator(name *shimast.Node) bool {
	if made := name.Parent.Initializer(); made != nil && skipOuter(made).Kind == shimast.KindNewExpression ||
		!analyzer.fitsGenerator(analyzer.checker.GetTypeAtLocation(name)) {
		return false
	}

	return analyzer.steppedEffect(name).changed
}

// collectHiddenRunner records what a function of the library makes that runs functions it got
// later, at a step or at the end of a block: values.map(change) for an iterator, and a new
// DisposableStack.
func (analyzer *Analyzer) collectHiddenRunner(call *shimast.Node) {
	index := analyzer.effects.members
	made := analyzer.checker.GetTypeAtLocation(call)
	gets := slices.ContainsFunc(writtenValues(call), analyzer.canBeObject)

	switch {
	case made == nil || !analyzer.isReferenceType(made) || analyzer.isArrayLike(made):
	case hidesObject(made):
		index.hidesRunners = index.hidesRunners || gets && standardFunctionOf(
			analyzer.checker.GetResolvedSignature(call).Declaration()).owner == reflectNamespace
	case !slices.Contains(index.runners, made) && analyzer.runsLater(made, gets):
		index.runners = append(index.runners, made)
	default:
	}
}

// runsLater reports whether an object of the library with a type can run functions of the project
// after the call that made it: an iterator when the call got an object, and one that using ends.
func (analyzer *Analyzer) runsLater(made *shimchecker.Type, gets bool) bool {
	if hasMemberAmong(analyzer, made, iteratorNames()) {
		return gets && !analyzer.iteratesOutside(made)
	}

	return hasMemberAmong(analyzer, made, disposingNames())
}

func disposingNames() []string { return []string{disposeSymbol, asyncDisposeSymbol} }

// madeByGenerator is the call of a generator that gives an iterator, where the code shows it: the
// call itself, or a constant with it. It is nil anywhere else.
func (analyzer *Analyzer) madeByGenerator(iterator *shimast.Node) *shimast.Node {
	iterator = skipOuter(iterator)
	if iterator.Kind == shimast.KindIdentifier {
		symbol := analyzer.valueSymbol(iterator)
		if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
			return nil
		}

		iterator = skipOuter(symbol.ValueDeclaration().Initializer())
	}

	if !analyzer.isGeneratorCall(iterator) {
		return nil
	}

	return iterator
}

// steppedEffect is what a step through a value does with what a generator got: one of those behind its
// Symbol.iterator when nothing else can be there, and otherwise any of the project.
func (analyzer *Analyzer) steppedEffect(iterated *shimast.Node) parameterEffect {
	if !analyzer.canBeGenerator(iterated) {
		return noEffect()
	}

	index, members := analyzer.memberIndex(), analyzer.iterationFunctions(iterated)
	if len(members) == settings.EmptyLength || index.disguised || analyzer.hidesType(iterated) ||
		analyzer.hidesRunner(iterated, iteratorNames()) ||
		analyzer.fitsGenerator(analyzer.checker.GetTypeAtLocation(iterated)) {
		return analyzer.anyGeneratorEffect()
	}

	own := make([]*shimast.Node, settings.EmptyLength, len(members))

	for _, member := range members {
		if member.declaration == nil || !isGenerator(member.declaration) {
			// Such a function can return the iterator of every generator.
			return analyzer.anyGeneratorEffect()
		}

		own = append(own, member.declaration)
	}

	return analyzer.generatorEffect(own)
}

// anyGeneratorEffect is the generatorEffect of all generators of the project. It is the same for every
// step, and is kept once the effects are final.
func (analyzer *Analyzer) anyGeneratorEffect() parameterEffect {
	index := analyzer.memberIndex()
	if index.stepped != nil {
		return *index.stepped
	}

	effect := analyzer.generatorEffect(index.generators)
	if len(analyzer.effects.round) == settings.EmptyLength {
		index.stepped = &effect
	}

	return effect
}

// generatorEffect is what a step of any of some generators does with a value that it got.
func (analyzer *Analyzer) generatorEffect(generators []*shimast.Node) parameterEffect {
	result := noEffect()

	for _, generator := range generators {
		effects := analyzer.effectsOf(generator)
		result = result.changing(effects.receiver).changing(effects.further)

		for index := range argumentParameters(generator) {
			result = result.changing(effects.at(index))
		}
	}

	return result
}

// stepped applies what a step of an iterator changes at node: the iterator can be of a generator
// that changes what it got when it was called.
func (walker *ownershipWalker) stepped(node, iterator *shimast.Node) {
	analyzer := walker.analyzer
	if len(analyzer.memberIndex().generators) == settings.EmptyLength {
		return
	}

	if call := analyzer.madeByGenerator(iterator); call != nil {
		declaration := analyzer.functionValue(call.Expression())
		lent := walker.lentTo(call, declaration, analyzer.calledEffects(call, declaration))

		for index := range lent {
			walker.steppedWith(node, &lent[index])
		}

		return
	}

	if effect := analyzer.steppedEffect(iterator); effect.changed {
		walker.steppedWith(node, walker.anyGenerator(iterator, effect, walker.containerHolders(iterator)))
	}
}

// anyGenerator is what a step of one of some generators does with the holders of its iterator.
func (walker *ownershipWalker) anyGenerator(
	iterator *shimast.Node, effect parameterEffect, holders []*holder,
) *lentArgument {
	return &lentArgument{
		node: iterator, declared: nil, parameter: "", holders: holders,
		effect: effect, callback: false, callbackChanges: false,
		readonly: false, place: nil,
		into: "the iterator " + nodeText(walker.file, iterator),
	}
}

// effectOfPattern is what reading a value into a pattern does with what a generator got, when it can
// step through one: [first] = values. A default value is no part of the pattern.
func (analyzer *Analyzer) effectOfPattern(pattern *shimast.Node) parameterEffect {
	effect := noEffect()

	switch pattern.Kind {
	case shimast.KindArrayBindingPattern:
		effect = analyzer.steppedEffect(pattern)
	case shimast.KindArrayLiteralExpression:
		// The type of this pattern is that of its targets: only the value assigned shows what is iterated.
		value, _ := writtenValue(pattern)
		if value == nil {
			return analyzer.anyGeneratorEffect()
		}

		effect = analyzer.steppedEffect(value)
	default:
	}

	for _, part := range partsOfPattern(pattern) {
		if target := targetOfPart(part); target != nil {
			effect = effect.changing(analyzer.effectOfPattern(target))
		}
	}

	return effect
}

// targetOfPart is what a part of a pattern gives its value to, without the default value. It is nil
// for a place that is left out.
func targetOfPart(part *shimast.Node) *shimast.Node {
	part = skipOuter(part)

	switch part.Kind {
	case shimast.KindBindingElement:
		return part.Name()
	case shimast.KindPropertyAssignment:
		return targetOfPart(part.Initializer())
	case shimast.KindSpreadElement:
		return targetOfPart(part.Expression())
	case shimast.KindBinaryExpression:
		return targetOfPart(part.AsBinaryExpression().Left)
	default:
		return part
	}
}

func (walker *ownershipWalker) steppedWith(node *shimast.Node, lent *lentArgument) {
	if lent.effect.changed && len(lent.holders) > settings.EmptyLength {
		walker.changeLent(node, lent)
	}
}

// fitsGenerator reports whether the iterator of a generator of the project can have a type.
func (analyzer *Analyzer) fitsGenerator(receiver *shimchecker.Type) bool {
	return slices.ContainsFunc(analyzer.memberIndex().generators, func(generator *shimast.Node) bool {
		signature := analyzer.checker.GetSignatureFromDeclaration(generator)

		return signature == nil || analyzer.fits(analyzer.checker.GetReturnTypeOfSignature(signature), receiver)
	})
}

// canBeGenerator reports whether a value can be the iterator of a generator of the project.
func (analyzer *Analyzer) canBeGenerator(value *shimast.Node) bool {
	return analyzer.canBeObject(value) && (analyzer.memberIndex().disguised ||
		!analyzer.iteratesOutside(analyzer.checker.GetTypeAtLocation(value)))
}

// closing is the code that runs when a loop is left before its iterator has ended, or goes on with
// it, or nil when that changes nothing that somebody else can hold. A return has given its value
// before (ECMAScript, ForIn/OfBodyEvaluation and IteratorClose).
func (walker *ownershipWalker) closing(loop *shimast.Node) *lastCode {
	if loop.Kind != shimast.KindForOfStatement || !walker.analyzer.iterationRuns(loop.Expression()) {
		return nil
	}

	iterated := loop.Expression()

	return &lastCode{
		place: iterated, how: "the end of the loop over " + nodeText(walker.file, iterated),
		walk: func() bool {
			walker.stepped(iterated, iterated)

			return false
		},
	}
}
