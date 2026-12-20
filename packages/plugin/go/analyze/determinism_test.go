package analyze_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// renamedIdentifier is the identifier whose new name changed the answer of z3.
const renamedIdentifier = "quantity"

// bulkSource is the program of the cp200-unsupported fixture whose answer
// from z3 changed when quantity was renamed to units.
const bulkSource = `
export function isBulk(quantity: PositiveInt): boolean { return quantity > 10; }
export function lineTotal(price: NonNegative, quantity: PositiveInt): NonNegative {
  return isBulk(quantity) ? price * quantity * 0.9 : price * quantity;
}
`

// loopSource assigns several bindings in a loop, so the prover forgets them
// all at once.
const loopSource = `
export function accumulate(limit: PositiveInt): NonNegative {
  let first = 0; let second = 0; let third = 0; let fourth = 0; let fifth = 0;
  for (let index = 1; index <= limit; index++) {
    first = first + index; second = second + first; third = third + second; fourth = fourth + third;
    fifth = fifth + fourth;
  }
  return first + second + third + fourth + fifth;
}
`

// objectSource reads fields and elements and calls array methods, so its
// queries hold the constants of fields, elements and quantifiers.
const objectSource = `
type Item = { readonly sku: NonEmptyString; readonly price: NonNegative; readonly quantity: PositiveInt };
export function cheaper(items: readonly Item[], limit: NonNegative): NonNegative {
  const found = items.find((item: Item): boolean => item.price < limit);
  return found === undefined ? 0 : limit - found.price;
}
export function copied(item: Item): Item { return { ...item, sku: item.sku }; }
`

// queryLogSuffix names the log of a recording solver: its path plus this suffix.
const queryLogSuffix = ".smt2"

// recordingSolver returns a solver that runs the pinned z3 through a wrapper
// appending every query to the file at its path plus queryLogSuffix.
func recordingSolver(test *testing.T) *smt.Solver {
	test.Helper()

	// The wrapper is a shell script the solver runs, so it must be executable.
	const executablePermissions = 0o700

	solverPath := testenvironment.Z3(test)
	wrapper := filepath.Join(test.TempDir(), "z3")
	log, solver := shellQuoted(wrapper+queryLogSuffix), shellQuoted(solverPath)
	script := "#!/bin/sh\ntee -a " + log + " | " + solver + ` "$@"` + "\n"

	//nolint:gosec // the wrapper is a test executable in a temporary directory of the test
	writeError := os.WriteFile(wrapper, []byte(script), executablePermissions)
	if writeError != nil {
		test.Fatal(writeError)
	}

	return &smt.Solver{Path: wrapper, Rlimit: configuration.DefaultRlimit}
}

// shellQuoted quotes text as one word of a POSIX shell command.
func shellQuoted(text string) string {
	// A single quote ends the quoted word, adds an escaped quote and opens the next.
	const singleQuote, escapedSingleQuote = "'", `'\''`

	return singleQuote + strings.ReplaceAll(text, singleQuote, escapedSingleQuote) + singleQuote
}

// queriesOf analyses source and returns every SMT-LIB2 query sent to z3, in order.
func queriesOf(test *testing.T, source string) string {
	test.Helper()

	solver := recordingSolver(test)
	analyzeWithSolver(test, source, solver)

	queries, readError := os.ReadFile(solver.Path + queryLogSuffix)
	if readError != nil {
		test.Fatal(readError)
	}

	return string(queries)
}

// rename replaces every whole-word occurrence of the names in source.
func rename(source string, names map[string]string) string {
	return regexp.MustCompile(`\b[A-Za-z]+\b`).ReplaceAllStringFunc(source, func(word string) string {
		if replacement, found := names[word]; found {
			return replacement
		}

		return word
	})
}

// TestQueriesAreIndependentOfSourceNames verifies that renaming identifiers
// gives byte-identical SMT-LIB2 queries: z3 can answer differently for the
// same formula under other symbol names, so a name must never reach a query.
func TestQueriesAreIndependentOfSourceNames(test *testing.T) {
	test.Parallel()

	renamedSource := bulkSource + loopSource + objectSource

	baseline := queriesOf(test, renamedSource)
	if baseline == "" {
		test.Fatal("the analysis sent no query to z3")
	}

	for _, names := range []map[string]string{
		{renamedIdentifier: "qty", "price": "cost", "first": "zebra", "fifth": "alpha"},
		{renamedIdentifier: "units", "limit": "upperBound", "second": "aardvark", "index": "position"},
		{renamedIdentifier: "count", "isBulk": "isLargeOrder", "third": "middle", "fourth": "beta"},
		{renamedIdentifier: "numberOfItemsInTheShoppingCartOfTheCustomer", "price": "unitPriceBeforeAnyDiscount"},
		{"item": "line", "items": "lines", "sku": "code", "found": "match", "Item": "Product"},
	} {
		if renamed := queriesOf(test, rename(renamedSource, names)); renamed != baseline {
			test.Errorf(
				"renaming %v changed the queries.\n--- baseline ---\n%s\n--- renamed ---\n%s",
				names,
				baseline,
				renamed,
			)
		}
	}
}

// TestQueriesAreTheSameOnEveryRun verifies that analysing the same source
// again gives byte-identical queries (no Go map iteration order reaches them).
func TestQueriesAreTheSameOnEveryRun(test *testing.T) {
	test.Parallel()

	// Go randomizes map iteration on every range statement, so a few runs
	// expose an order that depends on it.
	const runs = 5

	baseline := queriesOf(test, loopSource)
	for run := range runs {
		if again := queriesOf(test, loopSource); again != baseline {
			test.Fatalf("run %d sent other queries.\n--- first run ---\n%s\n--- run ---\n%s", run, baseline, again)
		}
	}
}

// TestOpaqueValueIsMatchedAsAWholeSymbol verifies that an unanalysed value
// named variable1 does not make a disproof of variable10 unproven: only the
// whole symbol counts as a mention.
func TestOpaqueValueIsMatchedAsAWholeSymbol(test *testing.T) {
	test.Parallel()

	// amount is variable0, Date.now() is the unanalysed variable1 and the
	// results of half are variable2 to variable10.
	messages := analyzeSource(test, `
function half(value: NonNegative): NonNegative { return value / 2; }
export function wrong(amount: NonNegative): NonNegative {
  const now = Date.now();
  const second = half(amount); const third = half(second); const fourth = half(third);
  const fifth = half(fourth); const sixth = half(fifth); const seventh = half(sixth);
  const eighth = half(seventh); const ninth = half(eighth); const tenth = half(ninth);
  return tenth - 1;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")
}
