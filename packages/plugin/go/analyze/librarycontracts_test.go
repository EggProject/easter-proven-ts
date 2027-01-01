package analyze_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// withoutTheLibrary are modules whose proof needs a condition of the library for a
// variable of a loop, or whose wrong program gets a message with these conditions.
func withoutTheLibrary() map[string]string {
	return map[string]string{
		"a position that falls": `
export function countBelow(values: readonly number[], limit: number): number {
  let at = values.length;
  while (at > 0 && (values[at - 1] ?? 0) > limit) { at -= 1; }
  return 1;
}`,
		"two positions": `
export function middle(values: readonly number[]): number {
  let low = 0; let high = values.length - 1;
  while (low < high) { low += 1; high -= 1; }
  return 1;
}`,
		"a counter that is returned": `
export function count(values: readonly number[]): number {
  let found = 0;
  for (const value of values) { if (value > 1) { found += 1; } }
  return found;
}`,
		"a text that gets longer": `
export function line(): string {
  let text = "a";
  while (text.length < 5) { text += "b"; }
  return text;
}`,
		"a loop that never ends": `
export function waits(): number { let count = 0; while (count < 1) { count = count + 0; } return count; }`,
		"a loop with an unknown end": `
export function waits(limit: number): number { let count = 0; while (count !== limit) { count += 2; } return count; }`,
	}
}

// TestProofsWithoutTheLibrary analyses each module in a project that never imports the
// library, and in one where another file does: the messages have to be the same.
func TestProofsWithoutTheLibrary(test *testing.T) {
	test.Parallel()

	for name, text := range withoutTheLibrary() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			alone := expectSameMessages(test, text)
			if isWrong := strings.HasPrefix(name, "a loop"); isWrong != (len(alone) > settings.EmptyLength) {
				test.Errorf("the messages are %q", alone)
			}
		})
	}
}

// expectSameMessages compares the messages about a module in the two projects, and
// returns them.
func expectSameMessages(test *testing.T, text string) []string {
	test.Helper()

	module := moduleFile{name: mainModule, text: text}
	other := moduleFile{name: "other.ts", text: libraryImport +
		"export function same(value: PositiveInteger): PositiveInteger { return value; }"}

	alone := projectMessages(test, []moduleFile{module})

	beside := projectMessages(test, []moduleFile{module, other})
	if !slices.Equal(alone, beside) {
		test.Errorf("without the library:\n%s\nwith it:\n%s", strings.Join(alone, "\n"), strings.Join(beside, "\n"))
	}

	return alone
}
