package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The array methods the prover runs as loops (reduce, reduceRight) or
// models as a permutation (sort, toSorted).
const (
	reduceMethod      = "reduce"
	reduceRightMethod = "reduceRight"
	sortMethod        = "sort"
	toSortedMethod    = "toSorted"
	// foldParameters is the number of parameters of a reduce callback the
	// prover inlines: the accumulator and the element.
	foldParameters = 2
	// foldParametersWithIndex adds the index. The parameter behind it is the
	// array itself.
	foldParametersWithIndex = 3
	// initialValueArgument is the position of the initial value of reduce.
	initialValueArgument = 1
)

// libraryMethodCall returns the name of the standard library method a call
// calls on a known array with at most maximumArguments arguments, or "".
func (prover *prover) libraryMethodCall(node, callee *shimast.Node, receiver value, maximumArguments int) string {
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	method := callee.AsPropertyAccessExpression().Name().Text()
	if !isMethodCall(node, method) || receiver.array == nil || receiver.mayBeAbsent() ||
		len(node.Arguments()) > maximumArguments || !prover.callsStandardLibrary(node) {
		return ""
	}

	return method
}

// foldCallback returns the callback of reduce or reduceRight when the prover
// runs the call as a loop: a function or arrow expression, not async and not
// a generator, whose parameters are the accumulator, which has a name, and the
// element. It returns nil otherwise.
func foldCallback(node *shimast.Node) *shimast.Node {
	if len(node.Arguments()) == settings.EmptyLength {
		return nil
	}

	callback := skipOuter(node.Arguments()[settings.FirstElement])
	if !isFunctionExpression(callback) || len(callback.Parameters()) != foldParameters ||
		isPattern(callback.Parameters()[settings.FirstElement].Name()) || getsAllArguments(callback) ||
		!isPlainFunction(callback) {
		return nil
	}

	return callback
}

// isFoldWithoutArray reports whether the callback of reduce or reduceRight is
// written in the call and has no parameter for the array.
func isFoldWithoutArray(call *shimast.Node) bool {
	if len(call.Arguments()) == settings.EmptyLength {
		return false
	}

	callback := skipOuter(call.Arguments()[settings.FirstElement])

	return isFunctionExpression(callback) && len(callback.Parameters()) <= foldParametersWithIndex &&
		!getsAllArguments(callback)
}

// fold runs values.reduce(callback, initial) and reduceRight as a loop over
// the elements: the accumulator is the state, each iteration binds an
// arbitrary element and stores the result of the callback (inlined when it
// is one expression or one return, otherwise a value of its declared return
// type) in the accumulator. The order of the elements does not matter for
// the facts, so reduceRight is the same loop. Without an initial value the
// accumulator starts as an element, and an empty array throws.
func (prover *prover) fold(node, callee *shimast.Node, receiver value) (value, bool) {
	method := prover.libraryMethodCall(node, callee, receiver, foldParameters)
	callback := foldCallback(node)

	if method != reduceMethod && method != reduceRightMethod || callback == nil {
		return unknownValue(), false
	}

	accumulator := callback.Parameters()[settings.FirstElement]

	symbol := prover.symbolOf(accumulator.Name())
	if symbol == nil {
		return unknownValue(), false
	}

	initial := prover.foldInitial(node, receiver)
	prover.exposeFolded(callback, initial, receiver.array)

	if !initial.isScalar() {
		prover.obligateUnfollowed(node, callback, receiver.array, initial)
		what := nodeText(prover.file, node) + " (an accumulator that is not a number, string or boolean)"

		return prover.opaqueOf(node, what), true
	}

	prover.state.set(symbol, initial)
	label := "element of " + nodeText(prover.file, callee.Expression())

	specification := &loopSpecification{
		iteration: func() bool {
			prover.foldIteration(callback, receiver, label, method)

			return false
		},
		advance: nil, body: nil,
		iterated: nil, length: nil, lengthBefore: nil, element: nil, node: node,
		guard: nil, kind: method + " loop", unrollReason: "",
		carried: []*shimast.Symbol{symbol}, guardAfterBody: false, isEndless: false,
		changes: false, entered: noEpoch, run: unseenRun(),
	}

	prover.iterate(specification, receiver)

	switch {
	case len(node.Arguments()) <= initialValueArgument:
		specification.length = nil
		specification.unrollReason = "reduce without an initial value takes the first element as the accumulator"
	case method == reduceRightMethod:
		specification.length = nil
		specification.unrollReason = "reduceRight takes the elements from the end, whose position depends on the length"
	default:
	}

	prover.runLoop(specification)

	result := prover.state.at(symbol)
	prover.state.remove(symbol)

	return result, true
}

// obligateUnfollowed records the obligations of a fold that gathers objects, which no loop follows:
// what it starts with and what the callback gives back have the type of the parameter that gets them,
// and the elements that of theirs.
func (prover *prover) obligateUnfollowed(node, callback *shimast.Node, elements *arrayHandle, initial value) {
	method, argument := declarationName(calleeOf(node)), node.Arguments()[settings.FirstElement]
	gathered, element := callback.Parameters()[settings.FirstElement], callback.Parameters()[singleArgument]

	if hasOneType(element) {
		prover.obligateGivenElement(element, argument, elements, prover.callbackEpoch(argument), method)
	}

	if !hasOneType(gathered) {
		return
	}

	start := argument
	if len(node.Arguments()) > initialValueArgument {
		start = node.Arguments()[initialValueArgument]
	}

	declared, where := prover.annotatedShape(gathered), startPlace(gathered, start, method)
	if elements != nil {
		// The callback of an empty array never runs.
		where.condition = []smt.Term{
			smt.Compare(settings.GreaterThan, prover.snapshotOf(elements).length, smt.Number(settings.EmptyLength)),
		}
	}

	prover.obligateShape(declared, initial, where)

	where.node = callback
	if prover.analyzer.newFunctionComparison().valueGap(prover.annotatedShape(callback), declared) != "" {
		prover.obligateUnknown(declared, where, "the result of "+nodeText(prover.file, callback))
	}
}

// startPlace is where the callback of a fold gets what is gathered.
func startPlace(gathered, start *shimast.Node, method string) place {
	name := declarationName(gathered)

	return place{
		node:      start,
		target:    target(argumentPrefix+name, " of the "+method+" callback", passesPrefix+name, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}
}

// exposeFolded exposes the objects that reduce or reduceRight gives its callback:
// the initial value and the elements, through the types of its parameters and of
// its result, which can be each of them.
func (prover *prover) exposeFolded(callback *shimast.Node, initial value, elements *arrayHandle) {
	prover.exposeGathered(callback, initial, elements)

	element := callback.Parameters()[singleArgument]

	if !isPattern(element.Name()) && followsElements(elements) || !prover.analyzer.leavesArgumentsAlone(callback) {
		prover.exposeElements(prover.annotatedShape(element), elements)
	}
}

// exposeGathered is exposeFolded for what the callback gathers.
func (prover *prover) exposeGathered(callback *shimast.Node, initial value, elements *arrayHandle) {
	for _, place := range []*shimast.Node{firstParameter(callback), callback} {
		prover.exposeTo(prover.annotatedShape(place), initial)

		if elements != nil {
			prover.exposeElements(prover.annotatedShape(place), elements)
		}
	}
}

// annotatedShape is the type written for a parameter or for the result of a
// function, or a shape without checks.
func (prover *prover) annotatedShape(declaration *shimast.Node) *shape {
	if declaration.Type() == nil {
		return anythingShape()
	}

	return prover.analyzer.shapeOf(declaration.Type())
}

// foldInitial is the accumulator before the first iteration: the initial
// value, or an element of the array when there is none.
func (prover *prover) foldInitial(node *shimast.Node, receiver value) value {
	if len(node.Arguments()) > initialValueArgument {
		return prover.value(node.Arguments()[initialValueArgument])
	}

	element, facts := prover.anyElement(receiver.array, node, receiver.array.label+anyElementPath)
	prover.path = append(appendTerm(prover.path), facts...)

	return element
}

// foldIteration binds the element and the accumulator parameters, records
// that the accumulator passed satisfies the declared type of its parameter,
// and stores the result of the callback in the accumulator.
func (prover *prover) foldIteration(callback *shimast.Node, receiver value, label, method string) {
	parameters := callback.Parameters()
	accumulator := parameters[settings.FirstElement]
	symbol := prover.symbolOf(accumulator.Name())

	if accumulator.Type() != nil {
		prover.obligateShape(prover.analyzer.shapeOf(accumulator.Type()), prover.state.at(symbol),
			startPlace(accumulator, accumulator, method))
	}

	prover.bindElementParameter(parameters[singleArgument], receiver, label, method)
	prover.state.set(symbol, prover.foldResult(callback, method))
}

// foldResult is the result of a reduce callback: its expression evaluated
// with the parameters bound, or a value of its declared return type. The
// obligations inside the callback are proven when it is analysed as a
// function of its own.
func (prover *prover) foldResult(callback *shimast.Node, method string) value {
	if result := callbackResult(callback); result != nil {
		obligations := len(prover.obligations)
		inlined := prover.value(result)
		prover.obligations = prover.obligations[:obligations]

		return inlined
	}

	text := "result of the " + method + " callback"
	declared := prover.callbackReturnShape(callback)
	result, facts := prover.undecidedResult(declared, text, callback)
	prover.assume(facts, text+": "+shapeLabel(declared))

	return result
}

// permutation is values.toSorted(comparator) and values.sort(comparator):
// the result has the length of the array and each of its elements is an
// element of the array, with its facts. Their order is not modelled: an
// element read from the result is described as such, so a disproof that
// depends on it is CP200. The comparator must declare the types of its two
// parameters and its result; every element is an argument of it. sort
// returns the array itself, so its result shares the identity of the array.
func (prover *prover) permutation(node, callee *shimast.Node, receiver value) (value, bool) {
	method := prover.libraryMethodCall(node, callee, receiver, singleArgument)
	if method != sortMethod && method != toSortedMethod {
		return unknownValue(), false
	}

	label := nodeText(prover.file, callee) + "(...)"

	if len(node.Arguments()) == singleArgument && !prover.obligateComparator(node, receiver, method) {
		const why = " (the comparator does not declare the types of its two parameters and its result)"

		prover.nextEpoch()
		unknown := prover.unknownArray(label)
		unknown.snapshot = prover.unknownSnapshotBecause(label, why, why)

		return arrayOf(unknown), true
	}

	source := receiver.array
	copied, called := prover.snapshotOf(source), prover.epoch
	order := prover.orderOf(node, source)

	prover.sortingRan(node, callee, receiver, method, order)

	result := &arrayHandle{
		element:   nil,
		given:     givenElement(source),
		label:     label,
		mutable:   false,
		isInner:   false,
		undecided: "",
		epoch:     prover.epoch,
		fresh:     true,
		identity:  prover.numbered(madeIdentity()),
		split:     groupsOf(source),
		snapshot: arbitrarySnapshot(
			copied.length,
			func(node *shimast.Node, elementLabel string, exists smt.Term) (value, []smt.Term) {
				element, facts := prover.copiedElement(called, source, node, elementLabel, exists)

				return prover.unordered(element, elementLabel), facts
			},
			nil,
		),
	}

	prover.putInOrder(result.snapshot, source, order)

	if method == sortMethod {
		result.identity, result.mutable, result.element, result.fresh = source.identity, true, source.element, false
		result.split = source.split
	} else {
		shareElements(result, source)
	}

	return arrayOf(result), true
}

// sortingRan starts a new epoch when sorting can have changed something.
func (prover *prover) sortingRan(node, callee *shimast.Node, sorted value, method string, order *elementOrder) {
	changes := slices.ContainsFunc(node.Arguments(), prover.analyzer.changesInCallback)
	if method == sortMethod || changes {
		before := prover.epoch
		prover.nextEpoch()

		if !changes && prover.followedMethod(node, callee, sorted) != "" {
			prover.recordListChange(before, prover.sortingChange(sorted.array, order))
		}
	}

	if len(node.Arguments()) == settings.EmptyLength {
		// Without a comparator the elements are compared as texts.
		prover.ranMembers(callee, method, convertedMember)
	} else {
		prover.ranMembers(callee, method)
	}
}

// equalUnknown is a value that nobody knows, equal to a scalar one: its facts still hold, and a
// disproof does not rely on it.
func (prover *prover) equalUnknown(current value, reason, label string) value {
	equal := prover.opaqueValue(current.term.Sort, reason)
	prover.assume([]smt.Term{smt.Equal(equal.term, current.term)}, label)
	equal.absent = current.absent

	return equal
}

// unorderedReason describes a value read from an array after its elements moved or changed.
const unorderedReason = " (its position after the array changed is not modelled)"

// unordered is a value read from an array after a change, such as sorting, which a disproof must not
// rely on, because the position it was read from is not modelled.
func (prover *prover) unordered(current value, label string) value {
	return prover.undecided(current, label, unorderedReason)
}

// comparatorParameters is the number of parameters of a sort comparator.
const comparatorParameters = 2

// obligateComparator checks that the comparator of sort or toSorted is a
// function or arrow expression that declares the types of its two
// parameters and its result, and records that every element of the array
// is an argument of it. It reports false when the comparator does not.
func (prover *prover) obligateComparator(node *shimast.Node, receiver value, method string) bool {
	comparator := skipOuter(node.Arguments()[settings.FirstElement])
	if !isFunctionExpression(comparator) || len(comparator.Parameters()) != comparatorParameters ||
		comparator.Type() == nil {
		return false
	}

	for _, parameter := range comparator.Parameters() {
		if parameter.Type() == nil {
			return false
		}
	}

	// The array is read once, before the first call of the comparator, but a call
	// can change the fields of an element that a later one gets.
	called := prover.callbackEpoch(comparator)

	for _, parameter := range comparator.Parameters() {
		name := declarationName(parameter)
		element, facts := prover.anyElement(receiver.array, parameter.Name(), receiver.array.label+anyElementPath)
		prover.at(called, func() {
			prover.obligateContents(prover.analyzer.shapeOf(parameter.Type()), element, place{
				node:      node.Arguments()[settings.FirstElement],
				target:    target(argumentPrefix+name, " of the "+method+" comparator", passesPrefix+name, equalsText),
				path:      "",
				condition: facts,
				optional:  false,
				written:   false,
			})
		})
	}

	return true
}
