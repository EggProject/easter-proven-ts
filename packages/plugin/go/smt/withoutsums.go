package smt

import (
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// namedSums gives every sum and every difference of a query a constant of its own, with facts
// about it, and no circuit that adds. To compare two sums bit by bit takes z3 millions of steps,
// and how many depends on chance: that last - 1 <= 10 - (count + 1) when last <= 10 - count took
// between 24,000,000 and 35,000,000 with what stood around it, and takes 3,000,000 this way
// (Conchon et al., A three-tier strategy for reasoning about floating-point numbers in SMT). The
// facts are true of every sum, and a constant can have more values than the sum, so only a
// proof counts.
type namedSums struct {
	// constants are the constants by the text of their sum, and sums the sums by their constant.
	constants map[string]Term
	sums      map[string]namedSum
	// replaced are the terms of the definitions by their names.
	replaced map[string]Term
	// known are the readings of the terms that were read, by their text.
	known        map[string][]integerSum
	declarations []Declaration
	facts        []Term
}

// namedSum is a sum, or a difference when its right side is taken away.
type namedSum struct {
	constant, left, right Term
	rightCount            int
}

// withoutSums is the query with a constant for each sum, or nil when its goal compares no sum
// of integers.
func withoutSums(query *Query) *Query {
	if !mentionsSum(query.Goal) {
		return nil
	}

	naming := newNamedSums()
	goal := naming.apply(query.Goal)

	if !compareSums(naming.comparisonsIn(goal)) {
		return nil
	}

	hypotheses := make([]Term, len(query.Hypotheses))
	for index, hypothesis := range query.Hypotheses {
		hypotheses[index] = naming.apply(hypothesis)
	}

	compared := naming.comparisonsIn(slices.Concat(hypotheses, []Term{goal})...)
	naming.facts = append(naming.facts, comparisonFacts(compared)...)

	return &Query{
		Declarations: slices.Concat(query.Declarations, naming.declarations),
		Hypotheses:   slices.Concat(naming.facts, hypotheses),
		Goal:         goal,
		Observe:      nil,
	}
}

func newNamedSums() *namedSums {
	return &namedSums{
		constants: map[string]Term{}, sums: map[string]namedSum{}, replaced: map[string]Term{},
		known: map[string][]integerSum{}, declarations: nil, facts: nil,
	}
}

func mentionsSum(current Term) bool {
	return slices.ContainsFunc(Symbols(current), func(symbol string) bool {
		return symbol == sumHead || symbol == differenceHead
	})
}

func (naming *namedSums) apply(original Term) Term {
	if used := original.uses.find(original.Text); used != nil {
		return naming.definition(used)
	}

	parts := listParts(original.Text)
	if len(parts) == settings.EmptyLength {
		return original
	}

	var uses *definitions

	for index, part := range parts {
		replacement := naming.apply(termWith(part, original.Sort, original.uses))
		parts[index] = replacement.Text
		uses = uses.joined(replacement.uses)
	}

	text := settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis
	if isSum(parts) {
		return naming.constant(text, parts[settings.FirstElement],
			termWith(parts[leftOperand], Float, uses), termWith(parts[rightOperand], Float, uses))
	}

	return namedParts(termWith(text, original.Sort, uses))
}

func (naming *namedSums) definition(used *definition) Term {
	if known, found := naming.replaced[used.name]; found {
		return known
	}

	result := naming.apply(used.content)
	naming.replaced[used.name] = result

	return result
}

// constant is the constant of a sum, which gets its facts when the query has the sum for the
// first time.
func (naming *namedSums) constant(text, head string, left, right Term) Term {
	if known, found := naming.constants[text]; found {
		return known
	}

	created := Variable(settings.SumNamePrefix+strconv.Itoa(len(naming.constants)), Float)
	current := namedSum{constant: created, left: left, right: right, rightCount: added}

	if head == differenceHead {
		current.rightCount = takenAway
	}

	naming.constants[text] = created
	naming.sums[created.Text] = current
	naming.declarations = append(naming.declarations, Declaration{Name: created.Text, Sort: Float})
	naming.facts = append(naming.facts, sumFact(created, left, right))

	for _, reading := range naming.readSum(&current) {
		naming.facts = append(naming.facts, reading.sizeFacts(created)...)
	}

	return created
}
