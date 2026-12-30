package analyze

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// recursionProof proves that the codes that can run themselves again end. The
// provers of the functions record their calls, and proveRecursion decides them at
// the end, when every function has been executed.
type recursionProof struct {
	analyzer *Analyzer
	graph    *callGraph
	// calls are the calls that the provers reached, by their place.
	calls map[*shimast.Node][]*recordedCall
	// entries are the values of the parameters at the start of a function.
	entries map[*shimast.Node][]sizedValue
	// readToEnd are the parts of generators that a reader in the program reads to their end.
	readToEnd map[*recursivePart]bool
}

// recordedCall is a call inside of a strongly connected part, as the prover of
// the calling function reaches it.
type recordedCall struct {
	prover *prover
	// answers are the answers of the solver, by the goal and what is known: the relation of
	// two sizes is asked for each set of positions in a part.
	answers   map[string]bool
	arguments []sizedValue
	path      []smt.Term
	// known are the positions of the hypotheses that hold at the call.
	known []int
}

// sizedValue is a value and the length that it has at one moment.
type sizedValue struct {
	value  value
	length smt.Term
	// isMade says that the program has made the list, so that it has the methods of the
	// library.
	isMade bool
	// isSpread says that a call spreads the list, whose length is all that is known.
	isSpread bool
}

// The two sizes of a parameter.
const (
	// risingSize is the position of the negated value after the value itself.
	risingSize        = 1
	sizesOfAParameter = 2
)

func newRecursionProof(analyzer *Analyzer) *recursionProof {
	return &recursionProof{
		analyzer: analyzer, graph: analyzer.newCallGraph(), calls: map[*shimast.Node][]*recordedCall{},
		entries: map[*shimast.Node][]sizedValue{}, readToEnd: map[*recursivePart]bool{},
	}
}

// sized is a value with the length that an array has now.
func (prover *prover) sized(current value) sizedValue {
	length := unknownValue().term
	if current.array != nil {
		length = prover.snapshotOf(current.array).length
	}

	return sizedValue{value: current, length: length, isMade: false, isSpread: false}
}

// sizedArgument is sized for an argument, whose length can be known from the place that
// made it.
func (prover *prover) sizedArgument(argument *shimast.Node, current value) sizedValue {
	result := prover.sized(current)
	if length, isKnown := prover.lengthOfList(argument, current); isKnown {
		result.length, result.isMade = length, prover.analyzer.isMadeHere(argument)
	}

	return result
}

// codeOf is the function, or the class of a constructor: the call graph names a class.
func codeOf(function *shimast.Node) *shimast.Node {
	if function.Kind == shimast.KindConstructor {
		return function.Parent
	}

	return function
}

// entryOf is the value that a parameter has when it was just bound, for a function that can run
// itself again. An argument is compared with it, so the code that runs between the call and the
// body does not belong to it.
func (prover *prover) entryOf(function, parameter *shimast.Node) sizedValue {
	name := parameter.Name()
	if name.Kind != shimast.KindIdentifier || prover.analyzer.recursion.graph.component(codeOf(function)) == nil {
		return prover.sized(unknownValue())
	}

	return prover.sized(prover.state.at(prover.symbolOf(name)))
}

// startCode notes the function that the prover executes, and the values that its
// parameters got (entryOf), when the function can run itself again. Where code in front of the
// body can change an object, nobody knows how long a list was when the call gave it.
func (prover *prover) startCode(function *shimast.Node, entries []sizedValue) {
	code := codeOf(function)
	prover.code = code

	proof := prover.analyzer.recursion
	if proof.graph.component(code) == nil {
		return
	}

	changes := slices.ContainsFunc(codeInFront(function), prover.analyzer.canChange)
	for index, parameter := range function.Parameters() {
		if length := prover.lengthOfPattern(parameter); length.Text != "" {
			entries[index].length = length
		}

		if changes {
			entries[index].length = unknownValue().term
		}
	}

	proof.entries[code] = entries[leadingThisParameters(function):]
}

// codeInFront is the code that a call runs in front of the body: the defaults of the parameters,
// and the values that the fields of a class get.
func codeInFront(function *shimast.Node) []*shimast.Node {
	code := parameterCode(function)

	if function.Kind == shimast.KindConstructor {
		for _, member := range function.Parent.Members() {
			if member.Kind == shimast.KindPropertyDeclaration && !isStatic(member) {
				code = append(code, member.Initializer())
			}
		}
	}

	return slices.DeleteFunc(code, func(part *shimast.Node) bool { return part == nil })
}

// recordCall keeps the arguments of a call that stays inside of a strongly
// connected part. The iterations that bounded unrolling executes are only some of
// those that a loop can make, so they are left out.
func (prover *prover) recordCall(node *shimast.Node, arguments []value) {
	prover.noteBound(node, arguments)

	if prover.code == nil || prover.unrolledPosition != notUnrolling {
		return
	}

	graph := prover.analyzer.recursion.graph

	part := graph.component(prover.code)
	if part == nil || graph.runner(node) != prover.code ||
		!slices.ContainsFunc(part.runs, func(run codeRun) bool { return run.site == node && run.direct }) {
		return
	}

	proof := prover.analyzer.recursion
	proof.calls[node] = append(proof.calls[node], &recordedCall{
		prover: prover, arguments: prover.sizedArguments(node, arguments),
		path:  slices.Concat(prover.path, prover.outerNumbers()),
		known: prover.allPositions(), answers: map[string]bool{},
	})
}

// outerNumbers says which number the constants have that the code reads and that are declared outside
// of it, where the program writes the number. They are the same in every run.
func (prover *prover) outerNumbers() []smt.Term {
	var numbers []smt.Term

	for symbol, known := range prover.outerConstants {
		if !isNamedConstant(symbol.ValueDeclaration()) {
			continue
		}

		number, isNumber := prover.analyzer.finiteNumber(symbol.ValueDeclaration().Initializer())
		if !isNumber || !isPresentValue(&known, smt.Float) {
			continue
		}

		numbers = append(numbers, smt.And(
			smt.Compare(settings.GreaterOrEqual, known.term, smt.Number(number)),
			smt.Compare(settings.LessOrEqual, known.term, smt.Number(number)),
		))
	}

	slices.SortFunc(numbers, func(left, right smt.Term) int { return strings.Compare(left.Text, right.Text) })

	return numbers
}

// parameterPairs are the pairs of parameters whose sizes are compared.
type parameterPairs int

const (
	samePositions parameterPairs = iota
	everyPair
)

// changes are the size changes of all calls of a part.
func (proof *recursionProof) changes(part *recursivePart, pairs parameterPairs) []*sizeChange {
	limits := proof.limitsOf(part)
	changes := make([]*sizeChange, settings.EmptyLength, len(part.runs))

	for _, run := range part.runs {
		changes = append(changes, proof.changeOf(run, limits, pairs))
	}

	return changes
}

// changeOf is what one call does with the sizes: an arc holds only when it holds
// at every moment in which the prover reaches the call. A call that no prover
// reaches, such as the call of an accessor, has no arc.
func (proof *recursionProof) changeOf(run codeRun, limits *partLimits, pairs parameterPairs) *sizeChange {
	change := &sizeChange{from: run.from, into: run.code, arcs: map[changeArc]bool{}}
	if !run.direct || len(proof.calls[run.site]) == settings.EmptyLength {
		return change
	}

	for _, positions := range proof.comparedPositions(run, pairs) {
		proof.addArcs(change, run, limits, positions)
	}

	return change
}

// comparedPositions are the positions of the parameters of the caller and of the called
// function that are compared.
func (proof *recursionProof) comparedPositions(run codeRun, pairs parameterPairs) []changeArc {
	var positions []changeArc

	for from := range proof.entries[run.from] {
		for into := range proof.entries[run.code] {
			if from == into || pairs == everyPair {
				positions = append(positions, changeArc{from: from, into: into})
			}
		}
	}

	return positions
}

// addArcs adds the arcs between the sizes of two parameters.
func (proof *recursionProof) addArcs(change *sizeChange, run codeRun, limits *partLimits, positions changeArc) {
	for size := range sizesOfAParameter {
		relation := proof.relationOf(run, limits, comparedSize{from: positions.from, into: positions.into, size: size})
		if relation != unrelatedSizes {
			arc := changeArc{
				from: positions.from*sizesOfAParameter + size, into: positions.into*sizesOfAParameter + size,
			}
			change.arcs[arc] = relation == fallingSize
		}

		// What always falls never rises, and needs no question about it.
		if relation == fallingSize {
			return
		}
	}
}

// comparedSize names a parameter of the caller, a parameter of the called
// function, and which of the two sizes is compared.
type comparedSize struct {
	from, into, size int
}

// sizeRelation is what is proven about a size before and after a call.
type sizeRelation int

const (
	unrelatedSizes sizeRelation = iota
	equalOrFallingSize
	fallingSize
)

// relationOf is the weakest relation over all moments in which a call is reached.
func (proof *recursionProof) relationOf(run codeRun, limits *partLimits, compared comparedSize) sizeRelation {
	weakest := fallingSize

	for _, call := range proof.calls[run.site] {
		before, after := &proof.entries[run.from][compared.from], call.given(run.code, compared.into)
		if after == nil || proof.trustsForeignList(run, before, after) ||
			after.length.Text != "" && proof.changesInWaiting(run, compared) {
			return unrelatedSizes
		}

		weakest = min(
			weakest, call.relation(before, after, compared.size, proof.limitConstants(run.from, limits, compared.size)),
		)
		if weakest == unrelatedSizes {
			return unrelatedSizes
		}
	}

	return weakest
}

// trustsForeignList reports whether a call whose caller has left the stack gives a list that
// another program can have made. Such a list can have a slice that never gives a shorter
// one, and no full stack would stop the recursion.
func (proof *recursionProof) trustsForeignList(run codeRun, before, after *sizedValue) bool {
	return after.length.Text != "" && !after.isMade && !isSameValue(before, after) &&
		proof.graph.component(run.from).leavesStack()
}

// changesBeforeStart reports whether a list can get longer between a call that makes a generator and
// its first step, which is the first code that reads the list.
func (proof *recursionProof) changesBeforeStart(run codeRun, position int) bool {
	parameters := parametersOf(run.code)
	if !makesGenerator(run.code) || isReadAtOnce(run.site) {
		return false
	}

	if position >= len(parameters) || isRestParameter(parameters[position]) {
		return position >= len(parameters)
	}

	list := proof.analyzer.structures.argumentOf(run, parameters[position]).value

	return list == nil || !proof.analyzer.isMadeHere(list) || proof.analyzer.canGetLonger(list)
}

// changesInWaiting reports whether the length of a list can move against a size between a call that
// makes a generator and its first step. For the size that rises, taking an element out does that.
func (proof *recursionProof) changesInWaiting(run codeRun, compared comparedSize) bool {
	if compared.size == risingSize {
		return makesGenerator(run.code) && !isReadAtOnce(run.site)
	}

	return proof.changesBeforeStart(run, compared.into)
}

// canGetLonger reports whether code can add an element to a new list after it was given to a call.
func (analyzer *Analyzer) canGetLonger(list *shimast.Node) bool {
	symbol := analyzer.variableOf(skipOuter(list))
	if symbol == nil {
		// Nothing but the call has the new list.
		return false
	}

	places, isKnown := analyzer.placesNaming(symbol)

	return !isKnown || analyzer.structures.changesList(symbol, usesAmong(places), true, nil) != nil
}

// relation relates the value of a parameter with an argument: the value itself,
// or for risingSize the negated value.
func (call *recordedCall) relation(before, after *sizedValue, size int, kept map[string]bool) sizeRelation {
	if isSameValue(before, after) {
		return equalOrFallingSize
	}

	numbers := comparedNumbers(before, after)

	switch {
	case numbers.before.Text == "" || !call.isThere(&before.value) || !call.isThere(&after.value):
		return unrelatedSizes
	case numbers.areLengths && size == risingSize:
		return call.risingLengthRelation(&numbers, kept)
	case numbers.areLengths:
		return call.lengthRelation(&numbers)
	case numbers.before.Sort == smt.String:
		return call.textRelation(partSize{term: numbers.before}, partSize{term: numbers.after}, size, kept)
	default:
		return call.provenRelation(&numbers, size, kept)
	}
}

// provenRelation asks the solver how two numbers relate.
func (call *recordedCall) provenRelation(numbers *measuredNumbers, size int, kept map[string]bool) sizeRelation {
	falls, staysOrFalls := settings.LessThan, settings.LessOrEqual
	if size == risingSize {
		falls, staysOrFalls = settings.GreaterThan, settings.GreaterOrEqual
	}

	if call.proves(smt.Compare(falls, numbers.after, numbers.before), call.known) &&
		call.staysBounded(numbers, size, kept) {
		return fallingSize
	}

	if call.proves(smt.Compare(staysOrFalls, numbers.after, numbers.before), call.known) {
		return equalOrFallingSize
	}

	return unrelatedSizes
}

// lengthRelation asks the solver how the lengths of two lists relate. The largest length of
// a list is no hypothesis: a repetition that makes a list longer never reaches it. What
// makes a part shorter than its list holds without it (partSource.leavesOut).
func (call *recordedCall) lengthRelation(numbers *measuredNumbers) sizeRelation {
	without := *call
	without.known, without.path = nil, slices.Clone(call.path)

	for _, position := range call.known {
		if weaker, isLength := withoutLargestLength(call.prover.hypotheses[position]); isLength {
			without.path = append(without.path, weaker)
		} else {
			without.known = append(without.known, position)
		}
	}

	falls := smt.Compare(settings.LessThan, numbers.after, numbers.before)
	near := without.near(numbers)

	switch {
	case near.proves(falls, near.known) || without.proves(falls, without.known):
		return fallingSize
	case without.proves(smt.Compare(settings.LessOrEqual, numbers.after, numbers.before), without.known):
		return equalOrFallingSize
	default:
		return unrelatedSizes
	}
}

// risingLengthRelation is lengthRelation for a list that gets longer. As for a text, the proof needs
// a limit that does not come from the largest length of a list.
func (call *recordedCall) risingLengthRelation(numbers *measuredNumbers, kept map[string]bool) sizeRelation {
	return call.relationOf(
		smt.Compare(settings.GreaterThan, numbers.after, numbers.before),
		smt.Compare(settings.GreaterOrEqual, numbers.after, numbers.before),
		func() bool { return call.isLimited(numbers.before, kept) },
	)
}

// isLimited proves that every length for which the call is made is below a number that every run
// shares, from the path and from the parameters that no call of the part moves away.
func (call *recordedCall) isLimited(length smt.Term, kept map[string]bool) bool {
	below := *call
	below.path = append(slices.Clone(call.path), unboundedLengthFact(length))

	return below.proves(
		smt.Compare(settings.LessThan, length, smt.Number(smt.LargestSafeInteger)), below.positionsAbout(kept),
	)
}

// staysLimited is isLimited for the length that the prover has for a text.
func (call *recordedCall) staysLimited(text partSize, kept map[string]bool) bool {
	numbers := call.about(smt.String)

	return slices.ContainsFunc(call.prover.lengths, func(length *textLength) bool {
		return length.text.Text == text.term.Text && numbers.isLimited(length.number, kept)
	})
}

// near is the call with only those conditions that say what a part is: they lead from its size
// to other constants, such as the place where it starts, and stop at the size of the whole.
// They are enough for most parts, and the results of other calls do not make the question
// longer.
func (call *recordedCall) near(numbers *measuredNumbers) *recordedCall {
	whole, named := map[string]bool{}, map[string]bool{}
	addConstants(whole, numbers.before)
	addConstants(named, numbers.after)

	conditions := slices.Clone(call.path)
	for _, position := range call.known {
		conditions = append(conditions, call.prover.hypotheses[position])
	}

	for count := settings.EmptyLength; count != len(named); {
		count = len(named)

		for _, condition := range conditions {
			addConnected(named, whole, condition)
		}
	}

	maps.Copy(named, whole)

	result := *call
	result.known = call.positionsAbout(named)
	result.path = slices.DeleteFunc(slices.Clone(call.path), func(condition smt.Term) bool {
		return !namesOnly(condition, named)
	})

	return &result
}

// addConnected adds the constants of a condition that names one of them, except for those of
// the whole.
func addConnected(named, whole map[string]bool, condition smt.Term) {
	constants := map[string]bool{}
	addConstants(constants, condition)
	maps.DeleteFunc(constants, func(constant string, _ bool) bool { return whole[constant] })

	for constant := range constants {
		if named[constant] {
			maps.Copy(named, constants)

			return
		}
	}
}

// namesOnly reports whether a condition names nothing but some constants.
func namesOnly(condition smt.Term, allowed map[string]bool) bool {
	constants := map[string]bool{}
	addConstants(constants, condition)
	maps.DeleteFunc(constants, func(constant string, _ bool) bool { return allowed[constant] })

	return len(constants) == settings.EmptyLength
}

// withoutLargestLength is what lengthFact says about a length, without its upper bound. It
// reports false for every other hypothesis.
func withoutLargestLength(hypothesis smt.Term) (smt.Term, bool) {
	constants := map[string]bool{}
	addConstants(constants, hypothesis)

	if len(constants) != singleMember {
		return hypothesis, false
	}

	for name := range constants {
		length := smt.Variable(name, smt.Float)
		if lengthFact(length).Text == hypothesis.Text {
			return unboundedLengthFact(length), true
		}
	}

	return hypothesis, false
}

// textRelation asks the solver how the lengths of two texts relate. Conditions about texts and
// conditions about numbers together cost z3 a hundred times as much as each kind alone, so
// each query has one kind. For a text that gets longer the proof needs a limit that does not
// come from the largest length of a text.
func (call *recordedCall) textRelation(before, after partSize, size int, kept map[string]bool) sizeRelation {
	bounded := call.about(smt.Float)
	texts, numbers := bounded.withoutDefinitions(), call.about(smt.String).withoutDefinitions()

	if lengths, areKnown := call.lengthsOfTexts(before, after); areKnown && size != risingSize {
		return numbers.relationOfParts(&lengths, texts, before)
	}

	limits := numbers.limitsOf(before)
	texts.path, bounded.path = append(texts.path, limits...), append(bounded.path, limits...)

	if size == risingSize {
		return texts.relationOf(
			before.isShorterThan(after), before.isAtMost(after),
			func() bool { return bounded.staysShort(after, kept) || call.staysLimited(before, kept) },
		)
	}

	return texts.relationOf(
		after.isShorterThan(before), after.isAtMost(before), func() bool { return true },
	)
}

// hasLetter proves that a text is not empty.
func (call *recordedCall) hasLetter(text partSize) bool {
	alone := measuredNumbers{
		before: text.term, after: text.term, areLengths: false, absent: smt.BooleanLiteral(false),
	}
	near := call.near(&alone)

	return near.proves(text.isFilled(), near.known) || call.proves(text.isFilled(), call.known)
}

// relationOfParts relates the lengths of two texts, with what the conditions about texts say about
// the empty text.
func (call *recordedCall) relationOfParts(
	lengths *measuredNumbers, texts *recordedCall, before partSize,
) sizeRelation {
	if texts.hasLetter(before) {
		call.path = append(call.path, partSize{term: lengths.before}.isFilled())
	}

	relation := call.lengthRelation(lengths)
	if relation == fallingSize {
		return relation
	}

	return max(relation, call.relationOverParts(lengths, texts))
}

// relationOverParts relates two lengths again, when the code knows about another text that it is not
// empty: text.trim() can be the whole text, and only a part of it leaves something out.
func (call *recordedCall) relationOverParts(lengths *measuredNumbers, texts *recordedCall) sizeRelation {
	further := *call
	further.path = slices.Clone(call.path)

	for _, length := range call.prover.lengths {
		isCompared := length.number.Text == lengths.before.Text || length.number.Text == lengths.after.Text
		if !isCompared && texts.hasLetter(partSize{term: length.text}) {
			further.path = append(further.path, partSize{term: length.number}.isFilled())
		}
	}

	if len(further.path) == len(call.path) {
		return unrelatedSizes
	}

	return further.lengthRelation(lengths)
}

// withoutDefinitions is the call without the definitions, which cost z3 many steps. Those that
// name only texts are the largest lengths of all texts, and no relation of two texts needs them.
func (call *recordedCall) withoutDefinitions() *recordedCall {
	result := *call
	result.known = slices.DeleteFunc(slices.Clone(call.known), func(position int) bool {
		return call.prover.definitions[position]
	})

	return &result
}

// relationOf asks the solver whether a size falls, which counts only below a limit, or
// whether it stays or falls.
func (call *recordedCall) relationOf(falls, staysOrFalls smt.Term, hasLimit func() bool) sizeRelation {
	switch {
	case call.proves(falls, call.known) && hasLimit():
		return fallingSize
	case call.proves(staysOrFalls, call.known):
		return equalOrFallingSize
	default:
		return unrelatedSizes
	}
}

// limitsOf says about a text on which side of the numbers that the code compares its length
// with the length is, as far as the conditions about numbers show it.
func (call *recordedCall) limitsOf(text partSize) []smt.Term {
	var limits []smt.Term

	for _, length := range call.prover.lengths {
		if length.text.Text != text.term.Text {
			continue
		}

		itself := call.positionsAbout(map[string]bool{length.number.Text: true})

		for _, threshold := range slices.Sorted(maps.Keys(length.thresholds)) {
			limits = append(limits, call.sideOf(length.number, smt.Length(length.text), threshold, itself)...)
		}
	}

	return limits
}

// sideOf is the first relation of a length to a number that some conditions prove, stated for
// the length as a text has it.
func (call *recordedCall) sideOf(length, ofText smt.Term, threshold float64, known []int) []smt.Term {
	for _, operator := range []string{settings.GreaterOrEqual, settings.LessThan, settings.LessOrEqual} {
		if call.proves(smt.Compare(operator, length, smt.Number(threshold)), known) {
			return []smt.Term{smt.Compare(operator, ofText, smt.Number(threshold))}
		}
	}

	return nil
}

// lengthsOfTexts are the numbers that the prover has for the lengths of two texts.
func (call *recordedCall) lengthsOfTexts(before, after partSize) (measuredNumbers, bool) {
	result := measuredNumbers{
		before: unknownValue().term, after: unknownValue().term, areLengths: true, absent: smt.BooleanLiteral(false),
	}

	for _, length := range call.prover.lengths {
		if length.text.Text == before.term.Text {
			result.before = length.number
		}

		if length.text.Text == after.term.Text {
			result.after = length.number
		}
	}

	return result, result.before.Text != "" && result.after.Text != ""
}

// about is the call with only those conditions that name nothing of one sort.
func (call *recordedCall) about(without smt.Sort) *recordedCall {
	sorts := map[string]smt.Sort{}
	for _, declaration := range call.prover.declarations {
		sorts[declaration.Name] = declaration.Sort
	}

	names := func(condition smt.Term) bool {
		if smt.HasOperationOn(condition, without) {
			return true
		}

		constants := map[string]bool{}
		addConstants(constants, condition)
		maps.DeleteFunc(constants, func(constant string, _ bool) bool { return sorts[constant] != without })

		return len(constants) > settings.EmptyLength
	}

	return &recordedCall{
		prover: call.prover, arguments: call.arguments,
		path: slices.DeleteFunc(slices.Clone(call.path), names),
		known: slices.DeleteFunc(slices.Clone(call.known), func(position int) bool {
			return names(call.prover.hypotheses[position])
		}),
		answers: call.answers,
	}
}

// staysShort proves that a text which gets longer stays below a length that every run
// shares, from the path and from the parameters that no call of the part changes.
func (call *recordedCall) staysShort(text partSize, kept map[string]bool) bool {
	return call.proves(smt.LengthAtMost(text.term, smt.LargestSafeInteger), call.positionsAbout(kept))
}

// positionsAbout are the known hypotheses that name nothing but some constants.
func (call *recordedCall) positionsAbout(allowed map[string]bool) []int {
	return slices.DeleteFunc(slices.Clone(call.known), func(position int) bool {
		return !namesOnly(call.prover.hypotheses[position], allowed)
	})
}

// measuredNumbers are the numbers that a measure compares before and after a call. The
// first one has no text when there is no measure.
type measuredNumbers struct {
	before, after smt.Term
	// absent says when there is no value before the call.
	absent     smt.Term
	areLengths bool
}

// comparedNumbers are the two values, or the lengths of two lists.
func comparedNumbers(before, after *sizedValue) measuredNumbers {
	none := measuredNumbers{
		before: unknownValue().term, after: unknownValue().term, areLengths: false, absent: absentTerm(before.value),
	}

	switch {
	case before.value.isScalar() && after.value.isScalar():
		if before.value.term.Sort != after.value.term.Sort || before.value.term.Sort == smt.Boolean {
			return none
		}

		return measuredNumbers{
			before: before.value.term, after: after.value.term, areLengths: false, absent: none.absent,
		}
	case before.length.Text != "" && after.length.Text != "":
		return measuredNumbers{before: before.length, after: after.length, areLengths: true, absent: none.absent}
	default:
		return none
	}
}

// isSameValue reports whether an argument is the value that a parameter had at
// the start: the same term, or the same array.
func isSameValue(before, after *sizedValue) bool {
	switch {
	case absentTerm(before.value).Text != absentTerm(after.value).Text:
		return false
	case before.value.isScalar():
		return before.value.term.Text == after.value.term.Text && before.value.term.Sort == after.value.term.Sort
	case before.value.array != nil && after.value.array != nil:
		return before.value.array.identity == after.value.array.identity && before.length.Text == after.length.Text
	default:
		return false
	}
}

// proves reports whether the hypotheses at some positions and the path to the call
// prove a goal.
func (call *recordedCall) proves(goal smt.Term, positions []int) bool {
	asked := fmt.Sprint(goal.Text, positions, call.path)

	answer, isAnswered := call.answers[asked]
	if !isAnswered {
		// The ranges of the numbers show what a middle and a remainder are, which z3 decides slowly.
		answer = smt.EvidentInCases(call.prover.rangeQuery(positions, call.path), goal) ||
			call.prover.follows(positions, call.path, goal)
		call.answers[asked] = answer
	}

	return answer
}

// staysBounded proves that a number that falls stays above a number that every
// run shares, or below one when it rises. A bound that comes from a value made
// during the repetition is no bound: the length of a list is at most 4294967295,
// but a repetition that makes the list longer in every round fills the memory
// long before. So this proof uses only the path, the type of the number itself,
// and the parameters that no call of the part moves away. A number that falls also has a
// lower bound when every value for which the call is made has one, such as 0: the smallest safe
// integer is none.
func (call *recordedCall) staysBounded(numbers *measuredNumbers, size int, kept map[string]bool) bool {
	bound := smt.Compare(settings.LessThan, numbers.after, smt.Number(-smt.LargestSafeInteger))
	if size == risingSize {
		bound = smt.Compare(settings.GreaterThan, numbers.after, smt.Number(smt.LargestSafeInteger))
	}

	allowed := maps.Clone(kept)
	addConstants(allowed, numbers.before)
	addConstants(allowed, numbers.absent)

	if size != risingSize && call.isAboveSmallest(numbers) {
		return true
	}

	return call.proves(smt.Not(bound), call.positionsAbout(allowed))
}

// isAboveSmallest reports whether the type of a parameter and the path to the call keep its value
// above the smallest safe integer at every call.
func (call *recordedCall) isAboveSmallest(numbers *measuredNumbers) bool {
	entry := map[string]bool{}
	addConstants(entry, numbers.before)
	addConstants(entry, numbers.absent)

	return call.proves(smt.Or(
		numbers.absent, smt.Compare(settings.GreaterThan, numbers.before, smt.Number(-smt.LargestSafeInteger)),
	), call.positionsAbout(entry))
}

// isThere reports whether a value is proven to be neither undefined nor null at the call.
func (call *recordedCall) isThere(current *value) bool {
	return !current.mayBeAbsent() || call.proves(smt.Not(absentTerm(*current)), call.known)
}

// partLimits are the positions of the parameters that give a repetition its limits.
type partLimits struct {
	// kept are the parameters that every call of the part passes on unchanged.
	kept map[int]bool
	// steady are for each of the two sizes the parameters whose numbers never move in its
	// direction: a number that rises can be limited by one that never rises.
	steady [sizesOfAParameter]map[int]bool
}

// limitsOf finds the limits of a part.
func (proof *recursionProof) limitsOf(part *recursivePart) *partLimits {
	limits := &partLimits{
		kept: proof.keptPositions(part), steady: [sizesOfAParameter]map[int]bool{{}, {}},
	}

	var found [sizesOfAParameter]map[int]bool

	for size := range sizesOfAParameter {
		found[risingSize-size] = map[int]bool{}

		for position := range proof.entries[part.codes[settings.FirstElement]] {
			found[risingSize-size][position] = proof.isNumber(part, position) &&
				!slices.ContainsFunc(part.runs, func(run codeRun) bool {
					return !run.direct || len(proof.calls[run.site]) == settings.EmptyLength ||
						proof.relationOf(run, limits, comparedSize{from: position, into: position, size: size}) ==
							unrelatedSizes
				})
		}
	}

	limits.steady = found

	return limits
}

// isNumber reports whether a parameter is a number in every function of a part.
func (proof *recursionProof) isNumber(part *recursivePart, position int) bool {
	return all(part.codes, func(code *shimast.Node) bool {
		if position >= len(proof.entries[code]) {
			return false
		}

		entry := &proof.entries[code][position].value

		return isPresentValue(entry, smt.Float)
	})
}

// limitConstants are the constants of the limits for one size.
func (proof *recursionProof) limitConstants(code *shimast.Node, limits *partLimits, size int) map[string]bool {
	constants := proof.keptConstants(code, limits.kept)

	for position, isSteady := range limits.steady[size] {
		if isSteady {
			addConstants(constants, proof.entries[code][position].value.term)
		}
	}

	return constants
}

// keptPositions are the parameters that every call of a part passes on
// unchanged at the same position.
func (proof *recursionProof) keptPositions(part *recursivePart) map[int]bool {
	kept := map[int]bool{}

	for position := range proof.entries[part.codes[settings.FirstElement]] {
		kept[position] = !slices.ContainsFunc(part.runs, func(run codeRun) bool {
			calls := proof.calls[run.site]

			return !run.direct || len(calls) == settings.EmptyLength ||
				slices.ContainsFunc(calls, func(call *recordedCall) bool {
					given := call.given(run.code, position)

					return given == nil || position >= len(proof.entries[run.from]) ||
						position >= len(proof.entries[run.code]) ||
						!isSameValue(&proof.entries[run.from][position], given)
				})
		})
	}

	return kept
}

// keptConstants are the constants of the numbers, texts and booleans that every
// call of a part passes on. The length of a kept array is one of them only when
// nothing in the function can change an object: otherwise the array can grow.
func (proof *recursionProof) keptConstants(code *shimast.Node, kept map[int]bool) map[string]bool {
	constants := map[string]bool{}

	for position, entry := range proof.entries[code] {
		switch {
		case !kept[position]:
		case entry.value.isScalar():
			addConstants(constants, entry.value.term)
			addConstants(constants, absentTerm(entry.value))
		case entry.value.array != nil && !isClass(code) && !proof.analyzer.canChange(code.Body()):
			addConstants(constants, entry.length)
		default:
		}
	}

	return constants
}
