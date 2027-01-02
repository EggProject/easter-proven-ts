package analyze_test

import (
	"strings"
	"testing"
)

// TestElementsAreComparedOnce verifies that the elements of an array after a change are not
// compared with one another: they come from the elements before it, which are compared. Each
// change would repeat the facts about every two of them.
func TestElementsAreComparedOnce(test *testing.T) {
	test.Parallel()

	const pairsOfThree = 3

	messages := strings.Join(analyzeSource(test, `
export function f(list: number[], one: number, two: number, three: number): PositiveOrZeroNumber {
  list.push(1); list.push(2); list.push(3);
  return (list[one] ?? 0) + (list[two] ?? 0) + (list[three] ?? 0);
}
`), "\n")
	if compared := strings.Count(messages, "the same element at the same index"); compared != pairsOfThree {
		test.Errorf("want %d compared pairs, got %d:\n%s", pairsOfThree, compared, messages)
	}
}
