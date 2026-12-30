package analyze_test

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestPageTurnsAreCounted verifies that the emitted code counts the calls that a page makes for its own
// changes before its next task, and that it counts no listener of another event.
func TestPageTurnsAreCounted(test *testing.T) {
	test.Parallel()

	const (
		file    = "page-turns.txt"
		counted = "counted"
		helper  = "_turn("
	)

	expectPrograms(test, file)

	for _, program := range programsOf(test, file) {
		if isCounted := len(emitting(test, []string{program}, helper)) != settings.EmptyLength; isCounted !=
			strings.HasPrefix(program, counted) {
			test.Errorf("counted is %t for %q", isCounted, program)
		}
	}
}
