package analyze

import "testing"

// TestTriedIterations verifies what a message says about the numbers of iterations
// that the unrolling of a loop left out, because their state depends on another
// loop.
func TestTriedIterations(test *testing.T) {
	test.Parallel()

	const noneLeftOut, oneLeftOut, twoIterations, allLeftOut = 0, 1, 2, 3

	current := new(loop)
	current.unrolled = make([]unrolledIteration, twoIterations)

	const (
		found  = "unrolling up to 2 iterations from the start of the loop found no counterexample"
		reason = "a value at the start of the loop comes from another loop"
	)

	for left, want := range map[int]string{
		noneLeftOut: found,
		oneLeftOut:  found + ", without 1 of the numbers of iterations: " + reason,
		allLeftOut:  "bounded unrolling is not used: " + reason,
	} {
		if text := current.triedIterations(left); text != want {
			test.Errorf("%d left out: %q, want %q", left, text, want)
		}
	}
}
