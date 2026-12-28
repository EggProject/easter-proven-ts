package analyze

import (
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// madeValues are values that are made from others: each has the type of the
// first of its sources with one, and a value without a source is known.
type madeValues struct {
	answers  *typeAnswers
	sources  map[*shimast.Symbol][]*shimast.Symbol
	known    *shape
	searches map[*shimast.Symbol]int
}

func (made *madeValues) typeOf(symbol *shimast.Symbol) *shape {
	return made.answers.answer(typeQuestion{symbol: symbol, about: memberValue}, func() *shape {
		made.searches[symbol]++

		if made.sources[symbol] == nil {
			return made.known
		}

		for _, source := range made.sources[symbol] {
			if found := made.typeOf(source); found != nil {
				return found
			}
		}

		return nil
	})
}

// TestAnAnswerInsideACycleIsNotKept verifies that a question that was asked
// while the cycle around it was open gets its whole answer afterwards. Here
// first is made from second or from known, and second from first.
func TestAnAnswerInsideACycleIsNotKept(test *testing.T) {
	test.Parallel()

	first, second, known := &shimast.Symbol{}, &shimast.Symbol{}, &shimast.Symbol{}
	made := madeValues{
		answers:  newTypeAnswers(),
		sources:  map[*shimast.Symbol][]*shimast.Symbol{first: {second, known}, second: {first}},
		known:    newShape(shapeObject, "known"),
		searches: map[*shimast.Symbol]int{},
	}

	for _, symbol := range []*shimast.Symbol{first, second} {
		if made.typeOf(symbol) != made.known {
			test.Error("a value made from one with a type has none")
		}
	}

	const once = 1
	if made.searches[known] != once || made.searches[first] != once {
		test.Errorf("want one search for each answer outside of the cycle, got %v", made.searches)
	}
}

// TestAnAnswerFromTwoCyclesIsNotKept verifies that an answer found in an inner
// cycle waits for the outer one, too: fourth is made from third, whose own
// answer waits for second and with it for first.
func TestAnAnswerFromTwoCyclesIsNotKept(test *testing.T) {
	test.Parallel()

	first, second, third := &shimast.Symbol{}, &shimast.Symbol{}, &shimast.Symbol{}
	fourth, known := &shimast.Symbol{}, &shimast.Symbol{}
	made := madeValues{
		answers: newTypeAnswers(),
		sources: map[*shimast.Symbol][]*shimast.Symbol{
			first: {second, fourth, known}, second: {third, first}, third: {second}, fourth: {third},
		},
		known:    newShape(shapeObject, "known"),
		searches: map[*shimast.Symbol]int{},
	}

	for _, symbol := range []*shimast.Symbol{first, fourth} {
		if made.typeOf(symbol) != made.known {
			test.Error("a value made from one with a type has none")
		}
	}
}
