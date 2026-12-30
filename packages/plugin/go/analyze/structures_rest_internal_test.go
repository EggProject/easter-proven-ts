package analyze

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestCorrectWalksOverGraphs verifies that a walk that notes what it has visited, a list that grows by
// parts of what a place of it gives, and a recursion that changes its way once have no message.
func TestCorrectWalksOverGraphs(test *testing.T) {
	test.Parallel()
	eachWalk(test, "structures-rest-correct.txt", func(test *testing.T, errors []string) {
		test.Helper()

		if len(errors) > settings.EmptyLength {
			test.Error(strings.Join(errors, newline))
		}
	})
}

// TestWrongWalksOverGraphs verifies that the same forms keep their message when one line of them makes
// new values, forgets the visited ones or goes back.
func TestWrongWalksOverGraphs(test *testing.T) {
	test.Parallel()
	eachWalk(test, "structures-rest-wrong.txt", func(test *testing.T, errors []string) {
		test.Helper()

		if len(errors) == settings.EmptyLength {
			test.Error("the program has no message")
		}
	})
}
