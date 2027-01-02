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
// literals, the models are the same: a constant that equals none of them is another text. When
// two constants are compared, every comparison of few texts gets its constant, and a text that
// equals two others makes these equal (Bryant and Velev, Boolean satisfiability with transitivity
// constraints): then the models are the same, too.
type comparedTexts struct {
	isText map[string]bool
	// texts are the constants and the literals that are compared, in the order of the query.
	texts []string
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
		isText: map[string]bool{}, texts: nil, constants: map[string]Term{}, equal: map[string]Term{}, exclusions: nil,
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

	naming.relateAll()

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
	if left == right {
		return BooleanLiteral(true)
	}

	if isSecond(left, right) {
		left, right = right, left
	}

	comparison := left + settings.Space + right
	if known, found := naming.constants[comparison]; found {
		return known
	}

	naming.addText(left)
	naming.addText(right)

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

// isSecond reports whether the left text of a comparison is written behind the other one, so that
// both orders of it are the same comparison, and a literal stands behind a constant.
func isSecond(left, right string) bool {
	return isTextLiteral(left) || !isTextLiteral(right) && right < left
}

func (naming *comparedTexts) addText(text string) {
	if !slices.Contains(naming.texts, text) {
		naming.texts = append(naming.texts, text)
	}
}

// relateAll compares every two of the texts when two constants are compared, and says that a text
// which equals two others makes them equal.
func (naming *comparedTexts) relateAll() {
	if naming.isSame || len(naming.texts) > settings.MaximumComparedTexts {
		return
	}

	for third := range naming.texts {
		naming.relateBefore(third)
	}

	naming.isSame = true
}

// relateBefore relates a text with every two that stand before it.
func (naming *comparedTexts) relateBefore(third int) {
	for second := range third {
		for first := range second {
			naming.relate(naming.texts[first], naming.texts[second], naming.texts[third])
		}
	}
}

// relate says of three texts that when two pairs of them are equal, the third pair is.
func (naming *comparedTexts) relate(first, second, third string) {
	pairs := []Term{naming.pair(first, second), naming.pair(second, third), naming.pair(first, third)}

	for index, pair := range pairs {
		others := slices.Delete(slices.Clone(pairs), index, index+singleTerm)
		naming.exclusions = append(naming.exclusions, Or(Not(And(others...)), pair))
	}
}

// pair is whether two texts are equal. A literal has one way in which it is written.
func (naming *comparedTexts) pair(left, right string) Term {
	if isTextLiteral(left) && isTextLiteral(right) {
		return BooleanLiteral(left == right)
	}

	return naming.constant(left, right)
}
