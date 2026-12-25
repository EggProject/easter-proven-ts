package analyze

import (
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// TestIndependentParts verifies that candidates about a counter, its end and a
// text are divided into one part about the two numbers, which only a candidate
// connects, and one about the text, each with what is known about it alone. The
// counter gets its value by a replacement, and false belongs to both parts.
func TestIndependentParts(test *testing.T) {
	test.Parallel()

	const (
		startPosition = iota
		textPosition
		endPosition
	)

	var (
		counter = smt.Variable("variable0", smt.Float)
		start   = smt.Variable("variable1", smt.Float)
		end     = smt.Variable("variable2", smt.Float)
		text    = smt.Variable("variable3", smt.String)
		limit   = smt.Number(settings.Zero)
		empty   = smt.StringLiteral("")

		aboutStart = smt.Compare(settings.LessOrEqual, start, limit)
		aboutText  = smt.Equal(text, empty)
		aboutEnd   = smt.Compare(settings.GreaterOrEqual, end, limit)
		never      = smt.BooleanLiteral(false)

		ofCounter       = candidate{term: smt.Compare(settings.LessOrEqual, counter, limit), text: "counter"}
		ofText          = candidate{term: smt.Not(smt.Equal(text, empty)), text: "text"}
		ofCounterAndEnd = candidate{term: smt.Compare(settings.LessOrEqual, counter, end), text: "counter and end"}
	)

	var known prover

	known.hypotheses = []smt.Term{startPosition: aboutStart, textPosition: aboutText, endPosition: aboutEnd}

	parts := known.independentParts(
		known.allPositions(),
		[]smt.Term{aboutText, never, aboutEnd},
		[]candidate{ofCounter, ofText, ofCounterAndEnd},
		map[string]smt.Term{counter.Text: start},
	)

	expected := []independentPart{
		{
			candidates: []candidate{ofCounter, ofCounterAndEnd},
			known:      []int{startPosition, endPosition},
			path:       []smt.Term{never, aboutEnd},
		},
		{candidates: []candidate{ofText}, known: []int{textPosition}, path: []smt.Term{aboutText, never}},
	}

	if !slices.EqualFunc(parts, expected, func(left, right independentPart) bool {
		return slices.Equal(left.candidates, right.candidates) && slices.Equal(left.known, right.known) &&
			slices.Equal(left.path, right.path)
	}) {
		test.Errorf("the parts are %v, expected %v", parts, expected)
	}
}
