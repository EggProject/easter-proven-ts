package smt

import (
	"math"
	"slices"
	"strconv"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const absoluteHead = "fp.abs"

// namedWholes gives the question whether a variable is an integer a boolean constant of its
// own. The circuit that rounds a number takes z3 most of the steps of a query about counters,
// and how many depends on the order of the query: a proof with the facts about sums took
// between 270,000 and 20,000,000 steps, and takes at most 1,100,000 this way. A constant can
// have both values, so only a proof counts.
type namedWholes struct {
	rewriter  rewriting
	constants map[string]Term
	// answers are what isWhole said of the numbers asked for: the sides of a choice share their
	// parts, so the ways to them double with every choice.
	answers map[string]*Term
	// equal are the pairs of numbers that the query compares for equality.
	equal        []orderedPair
	declarations []Declaration
}

// withoutRoundings is the query with a constant for each question whether a number is an
// integer.
func withoutRoundings(query *Query) *Query {
	naming := namedWholes{
		rewriter:  rewriting{replace: nil, replaced: map[string]Term{}},
		constants: map[string]Term{}, answers: map[string]*Term{}, equal: nil, declarations: nil,
	}
	naming.rewriter.replace = naming.replacement

	hypotheses, goal := naming.rewriter.applyAll(query.Hypotheses), naming.rewriter.apply(query.Goal)

	facts := naming.facts()

	return &Query{
		Declarations: slices.Concat(query.Declarations, naming.declarations),
		Hypotheses:   slices.Concat(facts, hypotheses),
		Goal:         goal,
		Observe:      nil,
	}
}

// replacement is what stands for the question whether a number equals its rounding.
func (naming *namedWholes) replacement(parts []string, uses *definitions) *Term {
	if len(parts) != comparisonLength || parts[settings.FirstElement] != floatEqual {
		return nil
	}

	left, right := termWith(parts[comparedLeft], Float, uses), termWith(parts[comparedRight], Float, uses)

	rounded := opened(left)
	if !isRounding(rounded) {
		naming.equal = append(naming.equal, orderedPair{smaller: left, larger: right})

		return nil
	}

	if rounding := listParts(rounded.Text); rounding[len(rounding)-singleTerm] != right.Text {
		return nil
	}

	return naming.isWhole(right)
}

// isWhole says that a number is an integer, in the constants of its variables, or is nil when
// the number is the result of another operation.
func (naming *namedWholes) isWhole(number Term) *Term {
	if known, found := naming.answers[number.Text]; found {
		return known
	}

	answer := naming.readWhole(opened(number))
	naming.answers[number.Text] = answer

	return answer
}

// readWhole is isWhole for a number that was not asked for before.
func (naming *namedWholes) readWhole(content Term) *Term {
	if value, found := numberIn(content.Text); found {
		literal := BooleanLiteral(value == math.Trunc(value))

		return &literal
	}

	parts := listParts(content.Text)
	if len(parts) == settings.EmptyLength {
		return naming.constant(content)
	}

	switch parts[settings.FirstElement] {
	case choiceHead:
		return naming.choice(parts, content.uses)
	case negationHead, absoluteHead:
		return naming.isWhole(termWith(parts[singleTerm], Float, content.uses))
	default:
		return nil
	}
}

func (naming *namedWholes) choice(parts []string, uses *definitions) *Term {
	whenTrue := naming.isWhole(termWith(parts[chosenThen], Float, uses))
	whenFalse := naming.isWhole(termWith(parts[chosenElse], Float, uses))

	if whenTrue == nil || whenFalse == nil {
		return nil
	}

	chosen := IfThenElse(termWith(parts[chosenWhen], Boolean, uses), *whenTrue, *whenFalse)

	return &chosen
}

func (naming *namedWholes) constant(number Term) *Term {
	if known, found := naming.constants[number.Text]; found {
		return &known
	}

	created := Variable(settings.WholeNamePrefix+strconv.Itoa(len(naming.constants)), Boolean)
	naming.constants[number.Text] = created
	naming.declarations = append(naming.declarations, Declaration{Name: created.Text, Sort: Boolean})

	return &created
}

// facts say that of two equal numbers both are integers or none. A query with many paths compares
// the same two numbers in thousands of places.
func (naming *namedWholes) facts() []Term {
	var facts []Term

	for _, pair := range distinctPairs(naming.equal) {
		left, right := naming.isWhole(pair.smaller), naming.isWhole(pair.larger)
		if left != nil && right != nil {
			facts = append(facts, implies(apply(Boolean, floatEqual, pair.smaller, pair.larger), same(*left, *right)))
		}
	}

	return facts
}

// distinctPairs are the pairs, each once.
func distinctPairs(pairs []orderedPair) []orderedPair {
	seen := map[string]bool{}

	return slices.DeleteFunc(pairs, func(pair orderedPair) bool {
		known := seen[pair.text()]
		seen[pair.text()] = true

		return known
	})
}
