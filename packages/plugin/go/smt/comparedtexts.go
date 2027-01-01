package smt

import (
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// equality is the SMT-LIB2 spelling of the comparison of two terms of one sort.
const equality = "="

// The places in the list of a comparison: (= left right).
const (
	comparedLeft     = 1
	comparedRight    = 2
	comparisonLength = 3
)

// comparedTexts gives every comparison of two texts a boolean constant of its own, for the
// queries that do nothing else with a text. One text among numbers makes z3 leave its procedure
// for floating-point numbers, which costs it more than ten times as many steps. A constant that
// can be true or false whatever the texts are has more models than the comparison, so a proof
// counts. When every comparison is of a constant with a literal, and no constant equals two
// literals, the models are the same: a constant that equals none of them is another text.
type comparedTexts struct {
	isText map[string]bool
	// constants are the constants by the two texts of their comparison.
	constants map[string]Term
	// equal says of each constant that it is one of the literals it was compared with so far, and
	// exclusions that it is no two of them.
	equal      map[string]Term
	exclusions []Term
	// replaced are the terms of the definitions by their names.
	replaced     map[string]Term
	declarations []Declaration
	// isSame is set while no two constants are compared, and isPossible while no text is used
	// in another way.
	isSame     bool
	isPossible bool
}

// numbersQuery is a query that asks the same as another one about its numbers, without a text.
// isSame is set when its counterexamples are those of the other one.
type numbersQuery struct {
	query  Query
	isSame bool
}

// withoutTexts is the numbersQuery of a query, or nil when that one has no text, or does more with
// one than compare it.
func withoutTexts(query *Query) *numbersQuery {
	naming := comparedTexts{
		isText: map[string]bool{}, constants: map[string]Term{}, equal: map[string]Term{}, exclusions: nil,
		replaced: map[string]Term{}, declarations: nil, isSame: true, isPossible: true,
	}

	declarations := slices.DeleteFunc(slices.Clone(query.Declarations), func(declaration Declaration) bool {
		naming.isText[declaration.Name] = declaration.Sort == String

		return declaration.Sort == String
	})
	if len(declarations) == len(query.Declarations) {
		return nil
	}

	hypotheses := make([]Term, len(query.Hypotheses))
	for index, hypothesis := range query.Hypotheses {
		hypotheses[index] = naming.apply(hypothesis)
	}

	goal := naming.apply(query.Goal)
	if !naming.isPossible || len(naming.constants) == settings.EmptyLength {
		return nil
	}

	observe := slices.Clone(query.Observe)
	for index := range observe {
		observe[index].Term = naming.apply(observe[index].Term)
	}

	if !naming.isPossible {
		// A value that the counterexample shows is a text.
		observe, naming.isSame = nil, false
	}

	return &numbersQuery{
		query: Query{
			Declarations: slices.Concat(declarations, naming.declarations),
			Hypotheses:   slices.Concat(naming.exclusions, hypotheses),
			Goal:         goal,
			Observe:      observe,
		},
		isSame: naming.isSame,
	}
}

func (naming *comparedTexts) apply(original Term) Term {
	if used := original.uses.find(original.Text); used != nil {
		return naming.definition(used)
	}

	if naming.isTerm(original.Text) {
		naming.isPossible = false
	}

	parts := listParts(original.Text)
	if !naming.isPossible || len(parts) == settings.EmptyLength {
		return original
	}

	if len(parts) == comparisonLength && parts[settings.FirstElement] == equality &&
		naming.isTerm(parts[comparedLeft]) && naming.isTerm(parts[comparedRight]) {
		return naming.constant(parts[comparedLeft], parts[comparedRight])
	}

	var uses *definitions

	for index, part := range parts {
		replacement := naming.apply(termWith(part, original.Sort, original.uses))
		parts[index] = replacement.Text
		uses = uses.joined(replacement.uses)
	}

	text := settings.OpenParenthesis + strings.Join(parts, settings.Space) + settings.CloseParenthesis

	return namedParts(termWith(text, original.Sort, uses))
}

func (naming *comparedTexts) definition(used *definition) Term {
	if known, found := naming.replaced[used.name]; found {
		return known
	}

	result := naming.apply(used.content)
	naming.replaced[used.name] = result

	return result
}

// isTerm reports whether a part of a formula is a constant for a text or a literal.
func (naming *comparedTexts) isTerm(text string) bool {
	return naming.isText[text] || isTextLiteral(text)
}

func isTextLiteral(text string) bool { return strings.HasPrefix(text, `"`) }

// constant is the constant of a comparison, which is the same one in both orders.
func (naming *comparedTexts) constant(left, right string) Term {
	if isTextLiteral(left) {
		left, right = right, left
	}

	comparison := left + settings.Space + right
	if known, found := naming.constants[comparison]; found {
		return known
	}

	created := Variable(settings.ComparisonNamePrefix+strconv.Itoa(len(naming.constants)), Boolean)
	naming.constants[comparison] = created
	naming.declarations = append(naming.declarations, Declaration{Name: created.Text, Sort: Boolean})

	if isTextLiteral(left) || !isTextLiteral(right) {
		naming.isSame = false

		return created
	}

	if before, found := naming.equal[left]; found {
		naming.exclusions = append(naming.exclusions, Not(And(before, created)))
		created = Or(before, created)
	}

	naming.equal[left] = created

	return naming.constants[comparison]
}
