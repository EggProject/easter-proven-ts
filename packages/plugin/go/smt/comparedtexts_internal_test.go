package smt

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	firstText      = "first"
	middleText     = "middle"
	lastText       = "last"
	comparedNumber = "number"
)

// threeTexts asks whether the first and the last of three texts are equal when the given
// pairs are, beside a number that is above 0.
func threeTexts(pairs ...Term) *Query {
	number := Variable(comparedNumber, Float)

	return &Query{
		Declarations: []Declaration{
			{Name: firstText, Sort: String},
			{Name: middleText, Sort: String},
			{Name: lastText, Sort: String},
			{Name: comparedNumber, Sort: Float},
		},
		Hypotheses: append(pairs, Compare(settings.GreaterThan, number, Number(settings.Zero))),
		Goal:       Equal(Variable(firstText, String), Variable(lastText, String)),
		Observe:    []Observed{{Label: comparedNumber, Term: number}},
	}
}

// TestComparedTextsKeepTheAnswer verifies that the query without the texts has the answer of the
// one with them: two equal pairs of three texts make the third one equal, and a single one does
// not.
func TestComparedTextsKeepTheAnswer(test *testing.T) {
	test.Parallel()

	first, middle, last := Variable(firstText, String), Variable(middleText, String), Variable(lastText, String)
	one, two := StringLiteral("one"), StringLiteral("two")

	for name, asked := range map[string]comparedCase{
		"two equal pairs":       {query: threeTexts(Equal(first, middle), Equal(last, middle)), want: Proved},
		"one equal pair":        {query: threeTexts(Equal(first, middle)), want: Disproved},
		"equal to one literal":  {query: threeTexts(Equal(first, one), Equal(one, last)), want: Proved},
		"equal to two literals": {query: threeTexts(Equal(first, one), Equal(last, two)), want: Disproved},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			asked.check(test)
		})
	}
}

// comparedCase is a query of TestComparedTextsKeepTheAnswer and its answer.
type comparedCase struct {
	query *Query
	want  Status
}

func (asked *comparedCase) check(test *testing.T) {
	test.Helper()

	simpler := withoutTexts(asked.query)
	if simpler == nil || !simpler.isSame {
		test.Fatalf("the texts of the query are not left out: %v", simpler)
	}

	solver := Solver{open: nil, answers: nil, Path: testenvironment.Z3(test), Rlimit: settings.TestResourceLimit}

	for _, query := range []*Query{&simpler.query, asked.query} {
		result, askError := solver.ask(query)
		if askError != nil || result.Status != asked.want {
			test.Errorf("the answer is %v with the error %v, not %v", result.Status, askError, asked.want)
		}
	}
}

// TestAQueryThatUsesATextKeepsIt verifies that the texts stay in a query that asks for more than
// whether they are equal, and in one without a text nothing is left out.
func TestAQueryThatUsesATextKeepsIt(test *testing.T) {
	test.Parallel()

	first := Variable(firstText, String)

	withLength := threeTexts(Compare(settings.GreaterThan, Length(first), Number(settings.Zero)))
	if simpler := withoutTexts(withLength); simpler != nil {
		test.Errorf("the length of a text is left out: %v", simpler.query)
	}

	shown := threeTexts(Equal(first, Variable(middleText, String)))
	shown.Observe = append(shown.Observe, Observed{Label: firstText, Term: first})

	simpler := withoutTexts(shown)
	if simpler == nil || simpler.isSame || strings.Contains(simpler.query.Goal.Text, firstText) {
		test.Errorf("a counterexample without the text it shows counts: %v", simpler)
	}
}
