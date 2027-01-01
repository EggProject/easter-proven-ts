package analyze_test

import (
	"os"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// scriptStart starts every script the solver gets, so it counts the queries.
const scriptStart = "(set-option :encoding"

// recording is an analysis with every query it sent to z3, in order.
type recording struct {
	messages, queries []string
}

// recordedAnalysis analyses source and records its queries.
func recordedAnalysis(test *testing.T, source string) recording {
	test.Helper()

	solver := recordingSolver(test)
	result := analyzeWithSolver(test, source, solver)

	messages := make([]string, len(result.Diagnostics))
	for index, reported := range result.Diagnostics {
		messages[index] = reported.Message
	}

	return recording{messages: messages, queries: recordedQueries(test, solver)}
}

// recordedQueries are the queries that a solver of recordingSolver got.
func recordedQueries(test *testing.T, solver *smt.Solver) []string {
	test.Helper()

	recorded, readError := os.ReadFile(solver.Path + queryLogSuffix)
	if readError != nil && !os.IsNotExist(readError) {
		test.Fatal(readError)
	}

	// The text before the first script is no query.
	_, scripts, isAsked := strings.Cut(string(recorded), scriptStart)
	if !isAsked {
		return nil
	}

	return strings.Split(scripts, scriptStart)
}

// The numbers of rows, functions or calls the tests of this file repeat.
const (
	singleRow = 1
	// commonQuery is the number of queries for all rows of a table.
	commonQuery = 1
)

// expectQueries fails the test unless an analysis asked z3 a number of times.
func expectQueries(test *testing.T, queries []string, want int) {
	test.Helper()

	if len(queries) != want {
		test.Errorf("want %d queries, got %d:\n%s", want, len(queries), strings.Join(queries, "\n"))
	}
}

// rateTable is a table of rows of literals.
func rateTable(rows ...string) string {
	return "interface Rate { readonly code: NonEmptyString; readonly rate: PositiveOrZeroNumber }\n" +
		"export const rates: readonly Rate[] = [" + strings.Join(rows, ",\n") + "];\n"
}

// TestATableOfLiteralsIsOneQuery verifies that the goals without a constant are
// proven in one query, whatever the number of rows is. Each row had a query for
// every field.
func TestATableOfLiteralsIsOneQuery(test *testing.T) {
	test.Parallel()

	for _, count := range []int{singleRow, settings.FewTestRows, settings.ManyTestRows} {
		rows := make([]string, count)
		for index := range rows {
			rows[index] = `{ code: "C` + strings.Repeat("1", index) + `", rate: 1` + strings.Repeat("0", index) + ` }`
		}

		recorded := recordedAnalysis(test, rateTable(rows...))
		expectMessages(test, recorded.messages)
		expectQueries(test, recorded.queries, commonQuery)
	}
}

// TestAWrongRowIsReportedAlone verifies that wrong rows among right ones keep
// their diagnostics: the common query is asked again without them, and each has
// a query of its own.
func TestAWrongRowIsReportedAlone(test *testing.T) {
	test.Parallel()

	const commonQueries, wrongRows = 2, 2

	recorded := recordedAnalysis(test, rateTable(
		`{ code: "A", rate: 1 }`, `{ code: "", rate: 2 }`, `{ code: "B", rate: 3 }`, `{ code: "C", rate: -1 }`,
	))
	expectMessages(test, recorded.messages, "[CP100] Contract violated: initial value of variable rates[1].code",
		"[CP100] Contract violated: initial value of variable rates[3].rate")
	expectQueries(test, recorded.queries, commonQueries+wrongRows)
}

// TestAHypothesisNeedsNoQuery verifies that a goal that is a hypothesis, or a
// condition of its own path, is proven without z3.
func TestAHypothesisNeedsNoQuery(test *testing.T) {
	test.Parallel()

	recorded := recordedAnalysis(test, `
export function same(amount: PositiveOrZeroNumber): PositiveOrZeroNumber { return amount; }
export function copied(amounts: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] { return [...amounts]; }
`)
	expectMessages(test, recorded.messages)
	expectQueries(test, recorded.queries, settings.EmptyLength)
}

// lineTypes are the types of an object with fields of every kind the prover
// analyses.
const lineTypes = `
interface Line { sku: NonEmptyString; price: PositiveOrZeroNumber }
interface Order { id: NonEmptyString; total?: PositiveOrZeroNumber; lines: Line[]; first: Line }
`

// TestAPassedObjectNeedsNoQuery verifies that an object that has the declared
// type since it was checked is not proven again field by field. A chain of
// functions that pass an order on had a query for every field in every function.
func TestAPassedObjectNeedsNoQuery(test *testing.T) {
	test.Parallel()

	recorded := recordedAnalysis(test, lineTypes+`
function passed(order: Order): Order { return order; }
export function chosen(first: Order, second: Order, condition: boolean): Order {
  let order = passed(first); if (condition) { order = second; } return passed(order);
}
`)
	expectMessages(test, recorded.messages)
	expectQueries(test, recorded.queries, settings.EmptyLength)
}

// TestAChangedObjectIsProvenAgain verifies that the shortcut for an object that
// kept its type hides no wrong value: one written in a field, one an object
// literal holds, one of two objects a condition chooses from, one that another
// reference with a weaker type wrote, and one that was read and written back.
func TestAChangedObjectIsProvenAgain(test *testing.T) {
	test.Parallel()

	for name, wrong := range map[string]string{
		"written": `
export function wrong(order: Order): Order { order.first.price = order.first.price - 1; return order; }`,
		"literal": `
export function wrong(order: Order): Order { return { ...order, id: "" }; }`,
		"literal in a field": `
export function wrong(order: Order): Order { order.first = { sku: "a", price: -1 }; return order; }`,
		"chosen": `
export function wrong(line: Line, condition: boolean): Line { return condition ? line : { sku: "a", price: -1 }; }`,
		"weaker reference": `
interface Loose { price: number }
function spoil(loose: Loose): void { loose.price = -1; }
export function wrong(line: Line): Line { spoil(line); return line; }`,
		"element": `
export function wrong(order: Order): Order { order.lines.push({ sku: "a", price: -1 }); return order; }`,
		"weaker type": `
interface Loose { sku: string; price: number }
export function wrong(loose: Loose): Line { return loose; }`,
	} {
		test.Run(name, func(subtest *testing.T) {
			subtest.Parallel()

			if messages := analyzeSource(subtest, lineTypes+wrong); len(messages) == settings.EmptyLength {
				subtest.Error("the wrong program has no diagnostic")
			}
		})
	}
}

// TestAnUnanalysedFieldStaysUnproven verifies that a field whose condition the
// prover does not analyse is CP200, also in an object that kept its type.
func TestAnUnanalysedFieldStaysUnproven(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
interface Mixed { either: PositiveOrZeroNumber | NonEmptyString; pair: { inner: [PositiveOrZeroNumber, number] } }
export function passed(mixed: Mixed): Mixed { return mixed; }
`)
	expectMessages(test, messages, "[CP200] Contract not proven for return value.either",
		"[CP200] Contract not proven for return value.pair.inner")
}

// TestATypeInACycleKeepsItsCondition verifies that the condition inside a type
// is found whichever type of a cycle is looked at first. While First was
// decided, Second had only a provisional answer, and it was kept: a wrong Second
// passed without a diagnostic.
func TestATypeInACycleKeepsItsCondition(test *testing.T) {
	test.Parallel()

	const types = `
interface First { second?: Second; amount: PositiveOrZeroNumber }
interface Second { first: First }
`

	const wrong = `
export function wrong(amount: number): Second { return { first: { amount } }; }
`

	for _, earlier := range []string{"", `
export function first(): First { return { amount: 1 }; }`} {
		messages := analyzeSource(test, types+earlier+wrong)
		expectMessages(test, messages, "[CP100] Contract violated: return value.first.amount of wrong")
	}
}

// TestACounterexampleOfALoopNeedsNoInvariant verifies that a sum that can be
// infinite is disproved by unrolling its loop, before Spacer searches an
// invariant that cannot exist.
func TestACounterexampleOfALoopNeedsNoInvariant(test *testing.T) {
	test.Parallel()

	recorded := recordedAnalysis(test, `
export function sum(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let total: number = 0; for (const value of values) { total = total + value; } return total;
}
`)
	expectMessages(test, recorded.messages, "[CP100] Contract violated: return value of sum")

	if strings.Contains(strings.Join(recorded.queries, "\n"), settings.HornOptions) {
		test.Error("Spacer searched an invariant for a loop with a counterexample")
	}
}

// TestUnrolledFactsStayInTheirLoop verifies that a question behind a loop is
// proven without the facts of the iterations unrolled for its counterexamples:
// they are as many copies of the facts of the loop. The ranges of the numbers do not
// decide the difference, so z3 gets the question.
func TestUnrolledFactsStayInTheirLoop(test *testing.T) {
	test.Parallel()

	const calls, iterations, lastQuery = 10, 2, 1

	recorded := recordedAnalysis(test, `
function half(value: PositiveOrZeroNumber): PositiveOrZeroNumber { return value / 2; }
export function behind(values: readonly PositiveOrZeroNumber[], seed: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let last = 0; for (const value of values) { last = value; `+strings.Repeat("half(value); ", calls)+`}
  return seed - seed / 2;
}
`)
	expectMessages(test, recorded.messages)

	if facts := strings.Count(recorded.queries[len(recorded.queries)-lastQuery], "(assert "); facts > calls*iterations {
		test.Errorf("the question behind the loop has %d facts", facts)
	}
}
