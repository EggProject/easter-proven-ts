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
	rewriter  rewriting
	// known are the readings of the terms that were read, by their text.
	known        map[string][]integerSum
	declarations []Declaration
	facts        []Term
	// pairs are the numbers that the query compares.
	pairs []orderedPair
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

	// The facts about the sums of a long query are some times as long as the query.
	if AreLonger(append(slices.Clone(query.Hypotheses), query.Goal), settings.LongestScriptWithoutNames) {
		return nil
	}

	naming := newNamedSums()
	goal := naming.rewriter.apply(query.Goal)

	if !compareSums(naming.comparisonsIn(goal)) {
		return nil
	}

	hypotheses := naming.rewriter.applyAll(query.Hypotheses)
	compared := naming.comparisonsIn(slices.Concat(hypotheses, []Term{goal})...)
	naming.facts = append(naming.facts, comparisonFacts(compared)...)
	naming.facts = append(naming.facts, naming.monotone()...)

	return &Query{
		Declarations: slices.Concat(query.Declarations, naming.declarations),
		Hypotheses:   slices.Concat(naming.facts, hypotheses),
		Goal:         goal,
		Observe:      nil,
	}
}

func newNamedSums() *namedSums {
	naming := &namedSums{
		rewriter:  rewriting{replace: nil, replaced: map[string]Term{}},
		constants: map[string]Term{}, sums: map[string]namedSum{},
		known: map[string][]integerSum{}, declarations: nil, facts: nil, pairs: nil,
	}
	naming.rewriter.replace = naming.replacement

	return naming
}

func mentionsSum(current Term) bool {
	return slices.ContainsFunc(Symbols(current), func(symbol string) bool {
		return symbol == sumHead || symbol == differenceHead
	})
}

// replacement is the constant of a sum. left + right is right + left in Float64, too, so both
// have one constant.
func (naming *namedSums) replacement(parts []string, uses *definitions) *Term {
	if !isSum(parts) {
		return nil
	}

	parts = slices.Clone(parts)
	if parts[settings.FirstElement] == sumHead {
		slices.Sort(parts[leftOperand:])
	}

	created := naming.constant(
		settings.OpenParenthesis+strings.Join(parts, settings.Space)+settings.CloseParenthesis,
		parts[settings.FirstElement],
		termWith(parts[leftOperand], Float, uses), termWith(parts[rightOperand], Float, uses),
	)

	return &created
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
	naming.facts = append(naming.facts, current.boundFacts()...)

	for _, reading := range naming.readSum(&current) {
		naming.facts = append(naming.facts, reading.sizeFacts(created)...)
	}

	return created
}
