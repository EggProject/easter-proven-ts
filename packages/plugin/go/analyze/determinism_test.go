package analyze_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// renamedIdentifier is the identifier whose new name changed the answer of z3.
const renamedIdentifier = "quantity"

// bulkSource is the program of the cp200-unsupported fixture whose answer
// from z3 changed when quantity was renamed to units.
const bulkSource = `
export function isBulk(quantity: PositiveInteger): boolean { return quantity > 10; }
export function lineTotal(price: PositiveOrZeroNumber, quantity: PositiveInteger): PositiveOrZeroNumber {
  return isBulk(quantity) ? price * quantity * 0.9 : price * quantity;
}
`

// loopSource assigns several bindings in a loop, so the state of the loop
// and the candidates of Houdini hold constants of several bindings, created
// in declaration order. Each binding counts on its own: chained
// floating-point sums made every analysis take tens of seconds without
// testing anything more about names. foldSource reaches Spacer and bounded
// unrolling.
const loopSource = `
export function accumulate(limit: PositiveInteger): PositiveOrZeroNumber {
  let first = 0; let second = 0; let third = 0; let fourth = 0; let fifth = 0;
  for (let index = 1; index <= limit; index++) {
    first = first + 1; second = second + 2; third = third + 3; fourth = fourth + 4;
    fifth = fifth + 5;
  }
  return first;
}
`

// foldSource sums with reduce and forEach, so its queries hold the state of
// loops, their Houdini candidates, the Horn clauses for Spacer and the
// unrolled iterations.
const foldSource = `
export function summed(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return values.reduce((total: number, value: number): number => total + value, 0);
}
export function counted(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let seen = 0;
  values.forEach((value: PositiveOrZeroNumber): void => { if (value > 0) { seen = seen + 1; } });
  return seen;
}
`

// objectSource reads fields and elements and calls array methods, so its
// queries hold the constants of fields, elements and quantifiers.
const objectSource = `
type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };
export function cheaper(items: readonly Item[], limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const found = items.find((item: Item): boolean => item.price < limit);
  return found === undefined ? 0 : limit - found.price;
}
export function copied(item: Item): Item { return { ...item, sku: item.sku }; }
`

// ownershipSource keeps the facts of an object across a readonly borrow and
// recomputes them from the callee's parameter type after a mutable borrow,
// so its queries hold the constants those calls create.
const ownershipSource = `
type Priced = { readonly price: PositiveOrZeroNumber };
type Log = { entries: PositiveOrZeroNumber[] };
type Holder = { amount: PositiveOrZeroNumber };
function record(log: Log, view: Priced): void { log.entries.push(view.price); }
export function kept(log: Log): PositiveOrZeroNumber {
  const priced = { price: 5 }; record(log, priced); return priced.price - 5;
}
function halve(target: Holder): void { target.amount = target.amount / 2; }
export function recomputed(holder: { amount: number }): PositiveOrZeroNumber {
  if (!Number.isFinite(holder.amount) || holder.amount < 0) { return 0; }
  halve(holder);
  return holder.amount;
}
`

// asyncSource awaits project calls, Promise.resolve and Promise.all, so its
// queries hold the constants of resolved values.
const asyncSource = `
async function fetched(amount: PositiveOrZeroNumber): Promise<PositiveOrZeroNumber> { return amount; }
export async function settled(
  amount: PositiveOrZeroNumber,
  rebate: PositiveOrZeroNumber,
): Promise<PositiveOrZeroNumber> {
  const current = await fetched(amount);
  const pair = await Promise.all([fetched(rebate), Promise.resolve(current)]);
  return pair[1] - pair[0] >= 0 ? pair[1] - pair[0] : current - rebate;
}
`

// queryLogSuffix names the log of a recording solver: its path plus this suffix.
const queryLogSuffix = ".smt2"

// recordingSolver returns a solver that runs the pinned z3 through a wrapper
// appending every query to the file at its path plus queryLogSuffix.
func recordingSolver(test *testing.T) *smt.Solver {
	test.Helper()

	return wrappedSolver(test, shellQuoted(testenvironment.Z3(test))+` "$@"`)
}

// wrappedSolver returns a solver that gives every query to a shell command, and appends it to the
// file at its path plus queryLogSuffix.
func wrappedSolver(test *testing.T, command string) *smt.Solver {
	test.Helper()

	wrapper := filepath.Join(test.TempDir(), "z3")
	script := "#!/bin/sh\ntee -a " + shellQuoted(wrapper+queryLogSuffix) + " | " + command + "\n"

	// The wrapper is a shell script the solver runs, so it must be executable.
	//nolint:gosec // the wrapper is a test executable in a temporary directory of the test
	writeError := os.WriteFile(wrapper, []byte(script), settings.PrivateExecutableMode)
	if writeError != nil {
		test.Fatal(writeError)
	}

	return &smt.Solver{Path: wrapper, Rlimit: settings.ResourceLimit}
}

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

	renamedSource := bulkSource + loopSource + foldSource + objectSource + ownershipSource + asyncSource

	baseline := queriesOf(test, renamedSource)
	if baseline == "" {
		test.Fatal("the analysis sent no query to z3")
	}

	for index, names := range []map[string]string{
		{renamedIdentifier: "qty", "price": "cost", "first": "zebra", "fifth": "alpha"},
		{renamedIdentifier: "units", "limit": "upperBound", "second": "aardvark", "index": "position"},
		{renamedIdentifier: "count", "isBulk": "isLargeOrder", "third": "middle", "fourth": "beta"},
		{renamedIdentifier: "numberOfItemsInTheShoppingCartOfTheCustomer", "price": "unitPriceBeforeAnyDiscount"},
		{"item": "line", "items": "lines", "sku": "code", "found": "match", itemName: "Product"},
		{"total": "runningSum", "values": "amounts", "seen": "positives", "value": "worth", "summed": "added"},
		{
			"log": "journal", "view": "shown", entriesName: "records",
			"holder": "box", "amount": "sum", "priced": "tagged",
		},
		{"fetched": "looked", "settled": "waited", "current": "now", "pair": "both", "rebate": "reduction"},
	} {
		test.Run(strconv.Itoa(index), func(subtest *testing.T) {
			subtest.Parallel()

			if renamed := queriesOf(subtest, rename(renamedSource, names)); renamed != baseline {
				subtest.Errorf(
					"renaming %v changed the queries.\n--- baseline ---\n%s\n--- renamed ---\n%s",
					names,
					baseline,
					renamed,
				)
			}
		})
	}
}

// manyVariables changes some of many variables in one branch of a condition, so
// a join meets more than one difference.
const manyVariables = `
export function joined(flag: boolean, price: number, amount: number): PositiveOrZeroNumber {
  let first = price;
  let second = amount;
  let third = price;
  let fourth = amount;
  if (flag) { first = 1; second = 2; third = 3; fourth = 4; } else { third = 5; second = 6; }
  if (first < 0 || second < 0 || third < 0 || fourth < 0) { return 0; }
  return flag ? first : fourth;
}
`

// TestQueriesAreTheSameOnEveryRun verifies that analysing the same source
// again gives byte-identical queries (no Go map iteration order reaches them).
func TestQueriesAreTheSameOnEveryRun(test *testing.T) {
	test.Parallel()

	source := loopSource + foldSource + conditionsInARow(settings.ConditionsWithNamedParts) + manyVariables
	baseline := queriesOf(test, source)

	for run := range settings.DeterminismRuns {
		test.Run(strconv.Itoa(run), func(subtest *testing.T) {
			subtest.Parallel()

			if again := queriesOf(subtest, source); again != baseline {
				subtest.Errorf("other queries.\n--- first run ---\n%s\n--- run ---\n%s", baseline, again)
			}
		})
	}
}

// TestALengthIsComparedOnEitherSide verifies that a comparison of the length of
// a text with a number adds the fact about that number on either side of the
// operator: the fact saves z3 most of the steps.
func TestALengthIsComparedOnEitherSide(test *testing.T) {
	test.Parallel()

	for _, condition := range []string{"name.length < 10", "10 > name.length"} {
		queries := queriesOf(test, `
export function missing(name: string): PositiveOrZeroNumber {
  return `+condition+` ? 10 - name.length : 0;
}
`)
		if fact := "(= (< (str.len variable0) 10) (fp.lt variable"; !strings.Contains(queries, fact) {
			test.Errorf("the queries for %s lack %q:\n%s", condition, fact, queries)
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
function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return value / 2; }
export function wrong(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const now = Date.now();
  const second = half(amount); const third = half(second); const fourth = half(third);
  const fifth = half(fourth); const sixth = half(fifth); const seventh = half(sixth);
  const eighth = half(seventh); const ninth = half(eighth); const tenth = half(ninth);
  return tenth - 1;
}
`)
	expectMessages(test, messages, "[CP100] Contract violated: return value of wrong")
}
