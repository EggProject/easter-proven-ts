package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// An element of [...first, ...second] is one of first or one of second, and the
// other array can be empty (Contains and Append in the axioms of Dafny). So what is
// known about an element of first, such as that first has one, holds only when the
// element comes from there.

// spreadSearch looks for one element of an array literal in the arrays that it
// spreads. An array literal among them is no array of its own here: its element is one
// of its values or one of the arrays that it spreads. An array that is reached on
// several ways is searched once: whichever way the element came, it is one of that
// array.
type spreadSearch struct {
	node   *shimast.Node
	exists smt.Term
	// chosen has the condition under which the element comes from an array.
	chosen map[spreadSource]smt.Term
	label  string
	// candidates are the values that the element can be.
	candidates []candidateElement
	// inner are the array literals between the first one and the candidates.
	inner []innerLiteral
	// facts are what holds for the candidates.
	facts []smt.Term
}

// spreadSource is an array with the elements it had in an epoch.
type spreadSource struct {
	array *arrayHandle
	epoch int
}

// candidateElement is a value that the element can be. For one of a spread array, and
// for one that a spread literal lists, chosen has the condition under which the element
// comes from there.
type candidateElement struct {
	value  value
	chosen []smt.Term
}

// innerLiteral is an array literal that another one spreads, with the condition under
// which the element is one of its values or comes from an array that it spreads.
type innerLiteral struct {
	snapshot *arraySnapshot
	chosen   smt.Term
}

// literalElement is an arbitrary element of an array literal: one of its
// listed values or an element of one of its spread arrays. That the literal has an
// element follows from that: its length is a sum of the lengths of these arrays, which
// costs the solver many steps.
func (prover *prover) literalElement(
	snapshot *arraySnapshot, node *shimast.Node, label string, exists smt.Term,
) (value, []smt.Term) {
	if len(snapshot.parts) == singleArgument && snapshot.parts[settings.FirstElement].spread != nil {
		part := snapshot.parts[settings.FirstElement]

		return prover.copiedElement(part.epoch, part.spread, node, label, exists)
	}

	search := &spreadSearch{
		node: node, exists: exists, chosen: map[spreadSource]smt.Term{}, label: label,
		candidates: nil, inner: nil, facts: nil,
	}
	prover.searchLiteral(snapshot, search, nil)

	if len(search.candidates) == settings.EmptyLength {
		return prover.opaqueOf(node, label+" (an element of an empty array)"), []smt.Term{smt.BooleanLiteral(false)}
	}

	element, facts := prover.oneOf(search.candidates)
	facts = append(search.facts, facts...)

	for _, inner := range search.inner {
		inBounds := smt.And(exists, inner.chosen)
		facts = append(facts, quantifiedFacts(inner.snapshot, element, inBounds)...)
		inner.snapshot.read = append(
			inner.snapshot.read,
			readElement{value: element, inBounds: inBounds, index: nil, isDerived: false},
		)
	}

	return element, facts
}

// searchLiteral adds what an element of an array literal can be, and gives the
// condition under which it is one of them. listed is the condition under which it is one
// of the values that the literal lists; the first literal needs none.
func (prover *prover) searchLiteral(snapshot *arraySnapshot, search *spreadSearch, listed []smt.Term) smt.Term {
	chosen := slices.Clone(listed)

	for _, part := range snapshot.parts {
		if part.spread == nil {
			search.candidates = append(search.candidates, candidateElement{value: part.value, chosen: listed})
		} else {
			chosen = append(chosen, prover.searchSpread(spreadSource{array: part.spread, epoch: part.epoch}, search))
		}
	}

	return smt.Or(chosen...)
}

// searchSpread is searchLiteral for an array that a literal spreads.
func (prover *prover) searchSpread(source spreadSource, search *spreadSearch) smt.Term {
	if chosen, found := search.chosen[source]; found {
		return chosen
	}

	var chosen smt.Term

	prover.copied(source.epoch, source.array, func(snapshot *arraySnapshot) {
		if snapshot.literal {
			chosen = prover.searchLiteral(snapshot, search, prover.listedCondition(snapshot))
			search.inner = append(search.inner, innerLiteral{snapshot: snapshot, chosen: chosen})

			return
		}

		chosen = prover.freshVariable(smt.Boolean)
		element, facts := prover.elementOf(snapshot, search.node, search.label, smt.And(search.exists, chosen))
		search.candidates = append(search.candidates, candidateElement{value: element, chosen: []smt.Term{chosen}})
		search.facts = append(search.facts, implies(chosen, smt.And(facts...)))
	})

	search.chosen[source] = chosen

	return chosen
}

// listedCondition is the condition under which the element is one of the values that a
// literal lists: without it, a fact about every element of the literal would say nothing
// about them.
func (prover *prover) listedCondition(snapshot *arraySnapshot) []smt.Term {
	if !slices.ContainsFunc(snapshot.parts, func(part arrayPart) bool { return part.spread == nil }) {
		return nil
	}

	return []smt.Term{prover.freshVariable(smt.Boolean)}
}

// oneOf is a value that is one of candidates: for numbers, strings and
// booleans a new constant equal to one of them, for objects the candidates
// chosen by conditions.
func (prover *prover) oneOf(candidates []candidateElement) (value, []smt.Term) {
	values := make([]value, settings.EmptyLength, len(candidates))
	for _, candidate := range candidates {
		values = append(values, candidate.value)
	}

	terms, scalar := scalarTerms(values, values[settings.FirstElement].term.Sort)
	if scalar && !anyMayBeAbsent(values) {
		element := prover.freshVariable(terms[settings.FirstElement].Sort)

		options := make([]smt.Term, settings.EmptyLength, len(terms))
		for index, term := range terms {
			isElement := append(slices.Clone(candidates[index].chosen), smt.Equal(element, term))
			options = append(options, smt.And(isElement...))
		}

		return scalarValue(element), []smt.Term{smt.Or(options...)}
	}

	return mergedCandidates(candidates, prover.freshConditions(len(candidates)-singleArgument))
}

// mergedCandidates is the last candidate whose condition holds, or the first
// candidate, which has none.
func mergedCandidates(candidates []candidateElement, conditions []smt.Term) (value, []smt.Term) {
	first := candidates[settings.FirstElement]
	merged, facts := first.value, []smt.Term(nil)

	if len(first.chosen) > settings.EmptyLength {
		facts = append(facts, implies(smt.Not(smt.Or(conditions...)), smt.And(first.chosen...)))
	}

	for index, candidate := range candidates[singleArgument:] {
		merged = mergeValue(conditions[index], candidate.value, merged)

		if len(candidate.chosen) > settings.EmptyLength {
			facts = append(facts, implies(conditions[index], smt.And(candidate.chosen...)))
		}
	}

	return merged, facts
}

func (prover *prover) freshConditions(count int) []smt.Term {
	conditions := make([]smt.Term, settings.EmptyLength, count)
	for range count {
		conditions = append(conditions, prover.freshVariable(smt.Boolean))
	}

	return conditions
}
