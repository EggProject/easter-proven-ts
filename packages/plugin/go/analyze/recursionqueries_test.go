package analyze_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The numbers of calls that the test below compares.
const (
	fewCalls  = 4
	manyCalls = 16
)

// TestOneCallAsksNothingAboutTheOthers verifies that the questions about one recursive call do
// not get longer with the number of calls beside it. Each question had the length of every
// other part of the text, and eight calls did not end within minutes.
func TestOneCallAsksNothingAboutTheOthers(test *testing.T) {
	test.Parallel()

	few, many := longestQuestion(test, fewCalls), longestQuestion(test, manyCalls)
	if few == settings.EmptyLength || many != few {
		test.Errorf("want %d conditions in the longest question, got %d", few, many)
	}
}

// longestQuestion is the largest number of conditions in a question about a function that calls
// itself a number of times, each time with a shorter text.
func longestQuestion(test *testing.T, count int) int {
	test.Helper()

	var calls strings.Builder
	for position := range count {
		calls.WriteString("  f(text.slice(1 + " + strconv.Itoa(position) + "));\n")
	}

	source := "export function f(text: string): void {\n  if (text === \"\") { return; }\n" + calls.String() + "}\n"
	solver := recordingSolver(test)
	result := analyzeWithSolver(test, source, solver)

	for _, reported := range result.Diagnostics {
		test.Error(reported.Message)
	}

	recorded, readError := os.ReadFile(solver.Path + queryLogSuffix)
	if readError != nil {
		test.Fatal(readError)
	}

	longest := settings.EmptyLength

	for rest, isLeft := string(recorded), true; isLeft; {
		var question string

		question, rest, isLeft = strings.Cut(rest, "(check-sat")
		longest = max(longest, strings.Count(question, "(assert "))
	}

	return longest
}
