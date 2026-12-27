package analyze_test

import (
	"strings"
	"testing"
)

const (
	// leaseTypes has a value that a disposal changes, and one that only waits.
	leaseTypes = `
interface Plain { price: number }
const shared: Plain = { price: 5 };
class Lease { [Symbol.dispose](): void { shared.price = -1; } }
class LateLease { async [Symbol.asyncDispose](): Promise<void> {} }
`
)

// TestEndOfABlockRunsWhatItDisposes verifies that the code a using declaration
// runs at the end of its block ends the facts, however the block ends.
func TestEndOfABlockRunsWhatItDisposes(test *testing.T) {
	test.Parallel()

	for name, block := range map[string]string{
		"it ends":  "{ using lease = new Lease(); GUARD }",
		"a break":  "out: { using lease = new Lease(); GUARD break out; }",
		"an error": `try { using lease = new Lease(); GUARD throw new Error("late"); } catch { return shared.price; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			guard := "if (!Number.isFinite(shared.price) || shared.price < 0) { return 0; }"
			messages := analyzeSource(test, leaseTypes+"export function use(): PositiveOrZeroNumber {\n  "+
				strings.ReplaceAll(block, "GUARD", guard)+"\n  return shared.price;\n}\n")

			if !strings.Contains(strings.Join(messages, "\n"), "return value of use") {
				test.Fatalf("want an unproven return value, got %q", messages)
			}
		})
	}
}

// TestDisposalKeepsWhatItCannotChange verifies that a value no object holds
// keeps its facts, and that a function with await using waits at the end of the
// block, so what it changes afterwards changes during the caller.
func TestDisposalKeepsWhatItCannotChange(test *testing.T) {
	test.Parallel()

	expectCases(test, []effectCase{
		{name: "a value that no object holds", ends: nil, want: nil, source: leaseTypes + `
export function use(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  { using lease = new Lease(); }
  return price;
}
`},
		{name: "await using", ends: nil, source: leaseTypes + `
async function later(plain: Plain): Promise<void> { { await using lease = new LateLease(); } plain.price = -1; }
export function use(): number { const plain: Plain = { price: 1 }; void later(plain); return plain.price; }
`, want: []string{"[CP401] plain is used after it was moved into parameter plain of later"}},
	})
}
