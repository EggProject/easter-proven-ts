package analyze

import (
	"slices"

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
}

// recordedCall is a call inside of a strongly connected part, as the prover of
// the calling function reaches it.
type recordedCall struct {
	prover    *prover
	arguments []sizedValue
	path      []smt.Term
	// known are the positions of the hypotheses that hold at the call.
	known []int
}

// sizedValue is a value and the length that it has at one moment.
type sizedValue struct {
	value  value
	length smt.Term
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
		entries: map[*shimast.Node][]sizedValue{},
	}
}

// sized is a value with the length that an array has now.
func (prover *prover) sized(current value) sizedValue {
	length := unknownValue().term
	if current.array != nil {
		length = prover.snapshotOf(current.array).length
	}

	return sizedValue{value: current, length: length}
}

// startCode notes the function that the prover executes, and the values that its
// parameters have at the start, when the function can run itself again.
func (prover *prover) startCode(function *shimast.Node) {
	code := function
	if function.Kind == shimast.KindConstructor {
		code = function.Parent
	}

	prover.code = code

	proof := prover.analyzer.recursion
	if proof.graph.component(code) == nil {
		return
	}

	entries := make([]sizedValue, settings.EmptyLength, len(function.Parameters()))

	for _, parameter := range function.Parameters()[leadingThisParameters(function):] {
		entry := unknownValue()

		if name := parameter.Name(); name.Kind == shimast.KindIdentifier &&
			parameter.AsParameterDeclaration().DotDotDotToken == nil {
			entry = prover.state.at(prover.symbolOf(name))
		}

		entries = append(entries, prover.sized(entry))
	}

	proof.entries[code] = entries
}

// recordCall keeps the arguments of a call that stays inside of a strongly
// connected part. The iterations that bounded unrolling executes are only some of
// those that a loop can make, so they are left out.
func (prover *prover) recordCall(node *shimast.Node, arguments []value) {
	if prover.code == nil || prover.unrolledPosition != notUnrolling {
		return
	}

	graph := prover.analyzer.recursion.graph

	part := graph.component(prover.code)
	if part == nil || graph.runner(node) != prover.code ||
		!slices.ContainsFunc(part.runs, func(run codeRun) bool { return run.site == node && run.direct }) {
		return
	}

	sizes := make([]sizedValue, settings.EmptyLength, len(arguments))
	for _, argument := range arguments {
		sizes = append(sizes, prover.sized(argument))
	}

	proof := prover.analyzer.recursion
	proof.calls[node] = append(proof.calls[node], &recordedCall{
		prover: prover, arguments: sizes, path: slices.Clone(prover.path), known: prover.allPositions(),
	})
}

// parameterPairs are the pairs of parameters whose sizes are compared.
type parameterPairs int

const (
	samePositions parameterPairs = iota
	everyPair
)

// changes are the size changes of all calls of a part.
func (proof *recursionProof) changes(part *recursivePart, pairs parameterPairs) []*sizeChange {
	kept := proof.keptPositions(part)
	changes := make([]*sizeChange, settings.EmptyLength, len(part.runs))

	for _, run := range part.runs {
		changes = append(changes, proof.changeOf(run, kept, pairs))
	}

	return changes
}

// changeOf is what one call does with the sizes: an arc holds only when it holds
// at every moment in which the prover reaches the call. A call that no prover
// reaches, such as the call of an accessor, has no arc.
func (proof *recursionProof) changeOf(run codeRun, kept map[int]bool, pairs parameterPairs) *sizeChange {
	change := &sizeChange{from: run.from, into: run.code, arcs: map[changeArc]bool{}}
	if !run.direct || len(proof.calls[run.site]) == settings.EmptyLength {
		return change
	}

	for _, positions := range proof.comparedPositions(run, pairs) {
		proof.addArcs(change, run, kept, positions)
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
func (proof *recursionProof) addArcs(change *sizeChange, run codeRun, kept map[int]bool, positions changeArc) {
	for size := range sizesOfAParameter {
		relation := proof.relationOf(run, kept, comparedSize{from: positions.from, into: positions.into, size: size})
		if relation != unrelatedSizes {
			arc := changeArc{
				from: positions.from*sizesOfAParameter + size, into: positions.into*sizesOfAParameter + size,
			}
			change.arcs[arc] = relation == fallingSize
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
func (proof *recursionProof) relationOf(run codeRun, kept map[int]bool, compared comparedSize) sizeRelation {
	weakest := fallingSize

	for _, call := range proof.calls[run.site] {
		if compared.into >= len(call.arguments) {
			return unrelatedSizes
		}

		weakest = min(weakest, call.relation(
			&proof.entries[run.from][compared.from], &call.arguments[compared.into], compared.size,
			proof.keptConstants(run.from, kept),
		))
		if weakest == unrelatedSizes {
			return unrelatedSizes
		}
	}

	return weakest
}

// relation relates the value of a parameter with an argument: the value itself,
// or for risingSize the negated value.
func (call *recordedCall) relation(before, after *sizedValue, size int, kept map[string]bool) sizeRelation {
	if isSameValue(before, after) {
		return equalOrFallingSize
	}

	numbers := comparedNumbers(before, after)
	if numbers.before.Text == "" || numbers.areLengths && size == risingSize {
		return unrelatedSizes
	}

	return call.provenRelation(numbers, size, kept)
}

// provenRelation asks the solver how two numbers relate.
func (call *recordedCall) provenRelation(numbers measuredNumbers, size int, kept map[string]bool) sizeRelation {
	falls, staysOrFalls := settings.LessThan, settings.LessOrEqual
	if size == risingSize {
		falls, staysOrFalls = settings.GreaterThan, settings.GreaterOrEqual
	}

	if call.proves(smt.Compare(falls, numbers.after, numbers.before), call.known) &&
		(numbers.areLengths || call.staysBounded(numbers, size, kept)) {
		return fallingSize
	}

	if call.proves(smt.Compare(staysOrFalls, numbers.after, numbers.before), call.known) {
		return equalOrFallingSize
	}

	return unrelatedSizes
}

// measuredNumbers are the numbers that a measure compares before and after a call. The
// first one has no text when there is no measure.
type measuredNumbers struct {
	before, after smt.Term
	areLengths    bool
}

// comparedNumbers are the two values, or the lengths of two arrays.
func comparedNumbers(before, after *sizedValue) measuredNumbers {
	none := measuredNumbers{before: unknownValue().term, after: unknownValue().term, areLengths: false}

	switch {
	case before.value.mayBeAbsent() || after.value.mayBeAbsent():
		return none
	case before.value.isScalar() && after.value.isScalar():
		if before.value.term.Sort != smt.Float || after.value.term.Sort != smt.Float {
			return none
		}

		return measuredNumbers{before: before.value.term, after: after.value.term, areLengths: false}
	case before.value.array != nil && after.value.array != nil:
		return measuredNumbers{before: before.length, after: after.length, areLengths: true}
	default:
		return none
	}
}

// isSameValue reports whether an argument is the value that a parameter had at
// the start: the same term, or the same array.
func isSameValue(before, after *sizedValue) bool {
	switch {
	case before.value.mayBeAbsent() || after.value.mayBeAbsent():
		return false
	case before.value.isScalar():
		return before.value.term.Text == after.value.term.Text && before.value.term.Sort == after.value.term.Sort
	case before.value.array != nil && after.value.array != nil:
		return before.value.array.identity == after.value.array.identity && before.length.Text == after.length.Text
	default:
		return false
	}
}

// proves asks z3 whether the hypotheses at some positions and the path to the
// call prove a goal.
func (call *recordedCall) proves(goal smt.Term, positions []int) bool {
	result, solveError := call.prover.check(&question{
		replacements: nil, known: positions, path: call.path, observe: nil, goal: goal, shown: goal,
	}, positions)

	return solveError == nil && result.Status == smt.Proved
}

// staysBounded proves that a number that falls stays above a number that every
// run shares, or below one when it rises. A bound that comes from a value made
// during the repetition is no bound: the length of a list is at most 4294967295,
// but a repetition that makes the list longer in every round fills the memory
// long before. So this proof uses only the path, the type of the number itself,
// and the parameters that no call of the part changes.
func (call *recordedCall) staysBounded(numbers measuredNumbers, size int, kept map[string]bool) bool {
	bound := smt.Compare(settings.LessThan, numbers.after, smt.Number(-smt.LargestSafeInteger))
	if size == risingSize {
		bound = smt.Compare(settings.GreaterThan, numbers.after, smt.Number(smt.LargestSafeInteger))
	}

	own := map[string]bool{}
	addConstants(own, numbers.before)

	positions := slices.DeleteFunc(slices.Clone(call.known), func(position int) bool {
		constants := map[string]bool{}
		addConstants(constants, call.prover.hypotheses[position])

		for constant := range constants {
			if !own[constant] && !kept[constant] {
				return true
			}
		}

		return false
	})

	return call.proves(smt.Not(bound), positions)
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
					return position >= len(call.arguments) || position >= len(proof.entries[run.from]) ||
						position >= len(proof.entries[run.code]) ||
						!isSameValue(&proof.entries[run.from][position], &call.arguments[position])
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
		case entry.value.array != nil && !isClass(code) && !proof.analyzer.canChange(code.Body()):
			addConstants(constants, entry.length)
		default:
		}
	}

	return constants
}
