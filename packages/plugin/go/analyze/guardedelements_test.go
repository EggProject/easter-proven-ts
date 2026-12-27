package analyze_test

import (
	"strings"
	"testing"
)

// TestElementsThatAGuardChooses verifies that a callback such as (row): row is Loose says the
// type of what find and filter return: the field of a Loose takes every number, and that of a
// Strict does not.
func TestElementsThatAGuardChooses(test *testing.T) {
	test.Parallel()

	const (
		loose  = `(row: Loose | Strict): row is Loose => row.kind === "loose"`
		strict = `(row: Loose | Strict): row is Strict => row.kind === "strict"`
	)

	for name, one := range map[string]struct {
		body string
		want bool
	}{
		"find a Loose":    {body: `const one = rows.find(` + loose + `); if (one) { one.price = -1; }`, want: false},
		"find a Strict":   {body: `const one = rows.find(` + strict + `); if (one) { one.price = -1; }`, want: true},
		"filter a Loose":  {body: `for (const one of rows.filter(` + loose + `)) { one.price = -1; }`, want: false},
		"filter a Strict": {body: `for (const one of rows.filter(` + strict + `)) { one.price = -1; }`, want: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			messages := analyzeSource(test, `
interface Loose { kind: "loose"; price: number }
interface Strict { kind: "strict"; price: PositiveOrZeroNumber }
export function change(rows: (Loose | Strict)[]): void { `+one.body+` }
`)
			if got := strings.Contains(strings.Join(messages, "\n"), "value assigned to"); got != one.want {
				test.Errorf("a message about the assignment: %t, want %t: %q", got, one.want, messages)
			}
		})
	}
}
