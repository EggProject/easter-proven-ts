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
	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, owner),
		func(member *shimast.Symbol) bool {
			return slices.ContainsFunc(names, func(name string) bool {
				symbol, _ := strings.CutPrefix(name, symbolNameSign)

				return strings.HasPrefix(member.Name(), symbolNamePrefix+"@"+symbol+"@")
			})
		})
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

// generatorEffect is what a step of any generator of the project does with a value that it got.
func (analyzer *Analyzer) generatorEffect() parameterEffect {
	result := noEffect()

	for _, generator := range analyzer.memberIndex().generators {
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

	if !analyzer.canBeGenerator(iterator) {
		return
	}

	walker.steppedWith(node, walker.anyGenerator(iterator, walker.containerHolders(iterator)))
}

// anyGenerator is what a step of a generator that is not known does with the holders of its iterator.
func (walker *ownershipWalker) anyGenerator(iterator *shimast.Node, holders []*holder) *lentArgument {
	return &lentArgument{
		node: iterator, declared: nil, parameter: "", holders: holders,
		effect: walker.analyzer.generatorEffect(), callback: false, callbackChanges: false, readonly: false, place: nil,
		into: "the iterator " + nodeText(walker.file, iterator),
	}
}

// stepsInPattern reports whether a pattern steps through a value: [first] = values.
func stepsInPattern(pattern *shimast.Node) bool {
	steps := false

	visitAll(pattern, func(node *shimast.Node) {
		steps = steps || node.Kind == shimast.KindArrayBindingPattern || node.Kind == shimast.KindArrayLiteralExpression
	})

	return steps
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
