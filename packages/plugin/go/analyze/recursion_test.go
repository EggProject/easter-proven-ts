package analyze_test

import "testing"

// A chain of calls whose second call stands behind a return: no proof reaches this
// call, so nothing is known about its arguments.
func TestRecursionWithACallThatIsNeverReached(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, `
export function first(count: number): number { return second(count); }
export function second(count: number): number { return 2; return first(count); }
`), "[CP200] End not proven for the recursion first -> second -> first")
}
