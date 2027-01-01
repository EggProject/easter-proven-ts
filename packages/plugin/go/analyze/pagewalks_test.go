package analyze_test

import (
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestPageWalksThatEnd verifies that a recursion along the nodes of a page ends when it goes on in one
// direction of the tree and nothing puts nodes in.
func TestPageWalksThatEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "page-walks-that-end.txt")
}

// TestPageWalksThatMayNotEnd verifies that a recursion which can come back to a node is not proven.
func TestPageWalksThatMayNotEnd(test *testing.T) {
	test.Parallel()
	expectPrograms(test, "page-walks-that-may-not-end.txt")
}

// TestPageWalksThatAreCounted verifies that the emitted code counts the calls of a walk while which other
// nodes can come into the page, and that it counts no other walk.
func TestPageWalksThatAreCounted(test *testing.T) {
	test.Parallel()

	expectPrograms(test, countedWalks)

	programs := programsOf(test, countedWalks)
	if counted := emitting(test, programs, levelsCall); len(counted) != len(programs) {
		test.Errorf("every one has to be counted: %q, and these are: %q", programs, counted)
	}

	programs = programsOf(test, "page-walks-that-end.txt")
	if counted := emitting(test, programs, levelsCall); len(counted) != settings.EmptyLength {
		test.Errorf("none has to be counted, and these are: %q", counted)
	}
}

const (
	countedWalks = "page-walks-that-are-counted.txt"
	levelsCall   = "_levels("
)

// programsOf are the programs of a file in testdata, each with its name in the first line.
func programsOf(test *testing.T, file string) []string {
	test.Helper()

	written, readError := fs.ReadFile(os.DirFS("testdata"), file)
	if readError != nil {
		test.Fatal(readError)
	}

	return strings.Split(lineEnd+string(written), lineEnd+programSign)[settings.SecondArgument:]
}

// emitting are the programs whose emitted code calls a helper.
func emitting(test *testing.T, programs []string, helper string) []string {
	test.Helper()

	return slices.DeleteFunc(slices.Clone(programs), func(program string) bool {
		_, source, _ := strings.Cut(program, lineEnd)
		emitted := strings.Join(slices.Collect(maps.Values(analyzeResult(test, source).Rewritten)), lineEnd)

		return !strings.Contains(emitted, helper)
	})
}
