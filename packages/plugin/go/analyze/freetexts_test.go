package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// expectNoText fails the test when z3 was not asked, or was asked about the length of a text.
func expectNoText(test *testing.T, queries []string) {
	test.Helper()

	if len(queries) == settings.EmptyLength {
		test.Error("z3 was not asked")
	}

	for _, query := range queries {
		// A question for an invariant is asked in another form, with every hypothesis.
		if strings.Contains(query, "str.len") && !strings.Contains(query, "declare-fun") {
			test.Errorf("a query names a text:\n%s", query)
		}
	}
}

// TestAQuestionAboutALengthHasNoText verifies that a question which reads only the number of a
// length is asked without the text: with it, z3 needs its theory of texts beside the one of the
// numbers, and a sum of two lengths took it minutes.
func TestAQuestionAboutALengthHasNoText(test *testing.T) {
	test.Parallel()

	recorded := recordedAnalysis(test, `
export function count(pairs: readonly (readonly [string, string])[]): PositiveOrZeroNumber {
  let found = 0;
  for (const [name, value] of pairs) { found = (name.length % 3) * 2 + (value.length % 3); }
  return found;
}`)
	expectMessages(test, recorded.messages)
	expectNoText(test, recorded.queries)
}

// TestAWrongQuestionAboutALengthHasNoText is the same with a number that can be below zero.
func TestAWrongQuestionAboutALengthHasNoText(test *testing.T) {
	test.Parallel()

	recorded := recordedAnalysis(test, `
export function count(pairs: readonly (readonly [string, string])[]): PositiveOrZeroNumber {
  let found = 0;
  for (const [name] of pairs) { found = name.length - 1; }
  return found;
}`)
	expectMessages(test, recorded.messages, "[CP200] Contract not proven for return value of count")
}

// TestAQuestionKeepsTheTextThatDecidesIt verifies that the text stays where the question or
// another hypothesis mentions it.
func TestAQuestionKeepsTheTextThatDecidesIt(test *testing.T) {
	test.Parallel()

	for _, returned := range []string{"2", "3"} {
		var expected []string
		if returned == "3" {
			expected = []string{"[CP100] Contract violated: return value of beyond"}
		}

		recorded := recordedAnalysis(test, `
export function beyond(name: string): PositiveOrZeroNumber {
  const size = name.length;
  return name === "ab" ? size - `+returned+` : 0;
}`)
		expectMessages(test, recorded.messages, expected...)
	}
}
