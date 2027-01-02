package analyze_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// loopsAndJumpsWrongly are programs of TestLoopsAndJumps that give a wrong value.
const loopsAndJumpsWrongly = `
=== a case gives the tested value
export function f(amount: number): PositiveOrZeroNumber {
  switch (amount) { case -5: return amount; default: return 1; }
}
=== a case falls through into the wrong value
export function f(kind: number): PositiveOrZeroNumber {
  let found = 0;
  switch (kind) { case 1: found = -1; case 2: found = found * 2; break; default: found = 3; }
  return found;
}
=== a catch goes on after the test
function may(amount: number): void { if (amount > 9) { throw new Error("large"); } }
export function f(amount: number): PositiveOrZeroNumber {
  try { may(amount); if (!(amount >= 0)) { throw new Error("small"); } } catch { void 0; }
  return amount;
}
=== a finally replaces the result
export function f(): PositiveOrZeroNumber {
  try { return 1; } finally { return -1; }
}
=== a break leaves with the wrong value
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) { if (value > 3) { found = -1; break; } }
  return found;
}
=== a labelled continue keeps the wrong value
export function f(): PositiveOrZeroNumber {
  let found = 0;
  outer: for (let row = 0; row < 2; row += 1) {
    for (let column = 0; column < 2; column += 1) { found = -1; continue outer; }
    found = 0;
  }
  return found;
}
=== the numbers of a loop differ by a constant
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0; let down = 10;
  for (const value of values) { up = up + 1; down = down - 1; }
  return up + down - 11;
}
=== the last element is not the first one
export function f(values: readonly string[]): PositiveOrZeroNumber {
  let last = "";
  for (const value of values) { last = value; }
  return values.length === 2 && last !== values[0] ? -1 : 0;
}
=== an array that a loop fills
export function f(count: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const made: number[] = [];
  for (let index = 0; index < count; index += 1) { made.push(index); }
  return 0 - made.length;
}
=== a counterexample after ten iterations
export function f(): PositiveOrZeroNumber {
  let left = 9;
  for (let index = 0; index < 10; index += 1) { left = left - 1; }
  return left;
}
=== the sorted elements are in order
export function f(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = values.toSorted((left: number, right: number): number => left - right);
  return sorted.length > 1 ? sorted[0] - sorted[1] : 0;
}
=== a break out of a block around a loop over a set
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  outer: { for (const value of values) { found = 5; break outer; } found = -1; }
  return found;
}
=== a break out of a block around a loop over an array
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0; let found = 1;
  outer: {
    for (const value of values) { if (count >= 1) { found = 5; break outer; } count = count + 1; }
    if (count === 1) { found = -1; }
  }
  return found;
}
`

// loopsAndJumpsCorrectly are programs of TestLoopsAndJumps that are correct.
const loopsAndJumpsCorrectly = `
=== a case gives the tested value
export function f(amount: number): PositiveOrZeroNumber {
  switch (amount) { case 5: return amount; default: return 1; }
}
=== a case falls through
export function f(kind: number): PositiveOrZeroNumber {
  let found = 0;
  switch (kind) { case 1: found = 1; case 2: found = found * 2; break; default: found = 3; }
  return found;
}
=== a catch that leaves
function may(amount: number): void { if (amount > 9) { throw new Error("large"); } }
export function f(amount: number): PositiveOrZeroNumber {
  try { may(amount); if (!(amount >= 0 && amount < 99)) { throw new Error("small"); } } catch { return 0; }
  return amount;
}
=== a finally replaces the wrong result
export function f(): PositiveOrZeroNumber {
  try { return -1; } finally { return 1; }
}
=== a break leaves with the tested value
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) { if (value > 3 && value < 9) { found = value; break; } }
  return found;
}
=== a labelled continue skips the wrong value
export function f(): PositiveOrZeroNumber {
  let found = 0;
  outer: for (let row = 0; row < 2; row += 1) {
    for (let column = 0; column < 2; column += 1) { found = 1; continue outer; }
    found = -1;
  }
  return found;
}
=== the numbers of a loop differ by a constant
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0; let down = 10;
  for (const value of values) { up = up + 1; down = down - 1; }
  return up + down - 10;
}
=== the last element
export function f(values: readonly string[]): PositiveOrZeroNumber {
  let last = "";
  for (const value of values) { last = value; }
  return values.length > 0 && last !== values[values.length - 1] ? -1 : 0;
}
=== an array that a loop fills
export function f(count: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const made: number[] = [];
  for (let index = 0; index < count; index += 1) { made.push(index); }
  return made.length;
}
=== ten iterations
export function f(): PositiveOrZeroNumber {
  let left = 10;
  for (let index = 0; index < 10; index += 1) { left = left - 1; }
  return left;
}
=== the sorted elements are in order
export function f(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = values.toSorted((left: number, right: number): number => left - right);
  return sorted.length > 1 ? sorted[1] - sorted[0] : 0;
}
=== a class with a constructor of its own beside push
class PriceError extends RangeError { constructor(message: string) { super(message); } }
export function fails(): never { throw new PriceError("large"); }
export function f(value: number): PositiveOrZeroNumber {
  const list: number[] = [];
  list.push(value);
  return 1 - list.length;
}
=== a local object beside Object.assign
interface Box { size: number }
export function fill(box: Box, other: Box): void { Object.assign(box, other); }
export function f(values: readonly number[]): PositiveOrZeroNumber {
  const box: Box = { size: 0 };
  for (const value of values) { box.size = 1; }
  return box.size;
}
=== a break out of a block around a loop over a set
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  outer: { for (const value of values) { found = 5; break outer; } found = 2; }
  return found;
}
=== a throw in a loop
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0; let found = 1;
  try {
    for (const value of values) { if (count >= 1) { throw new Error("two"); } count = count + 1; }
    if (count === 1) { found = 3; }
  } catch { found = 5; }
  return found;
}
=== a return in a loop in front of a finally
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  try {
    for (const value of values) { found = 3; return 5; }
    found = 2;
  } finally { if (found < 0) { return 1; } }
  return found;
}
`

// leftInDoubt are programs of TestALoopThatIsLeftForAPlaceFurtherOut that give a wrong value when
// no iteration leaves the loop.
const leftInDoubt = `
=== a throw in a loop over a set
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  try { for (const value of values) { throw new Error("found"); } found = -1; } catch { found = 5; }
  return found;
}
=== a throw in the second iteration
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0; let found = 1;
  try {
    for (const value of values) { if (count >= 1) { throw new Error("two"); } count = count + 1; }
    if (count === 1) { found = -1; }
  } catch { found = 5; }
  return found;
}
=== a return in a loop in front of a finally
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  try { for (const value of values) { found = 3; return 5; } found = -1; } finally { if (found < 0) { return found; } }
  return 1;
}
=== a continue of the loop around a loop
export function f(values: Set<number>): PositiveOrZeroNumber {
  let found = 1;
  outer: for (let index = 0; index < 3; index += 1) {
    for (const value of values) { found = 2; continue outer; }
    found = -1;
  }
  return found;
}
`

// iteratedTuples are correct programs of TestATupleHasItsElements.
const iteratedTuples = `
=== a loop over a tuple
export function f(pair: readonly [number, number]): PositiveOrZeroNumber {
  let found = -1;
  for (const value of pair) { found = 1; }
  return found;
}
=== forEach of a tuple with a rest
export function f(values: [number, ...number[]]): PositiveOrZeroNumber {
  let found = -1;
  values.forEach((value: number): void => { found = 1; });
  return found;
}
`

// changesNotFollowed are correct programs of TestAChangeThatIsNotFollowedGivesNoCounterexample.
const changesNotFollowed = `
=== a change by a number of elements that is not followed
export function f(count: number): PositiveOrZeroNumber {
  const list = [1, 2, 3];
  list.splice(0, count);
  return 3 - list.length;
}
=== a spread argument of push
export function f(values: readonly number[]): PositiveOrZeroNumber {
  const list: number[] = [];
  list.push(...values);
  return values.length - list.length;
}
=== an order that NaN breaks
export function f(values: readonly number[]): PositiveOrZeroNumber {
  const sorted = values.toSorted((left: number, right: number): number => left - right);
  return sorted.length > 1 && sorted[0] > sorted[1] ? -1 : 0;
}
`

// expectCode verifies that every program of a text gets one diagnostic with a code.
func expectCode(test *testing.T, programs, code string) {
	test.Helper()

	eachProgram(test, programs, func(test *testing.T, messages []string) {
		test.Helper()
		expectMessages(test, messages, code)
	})
}

// TestLoopsAndJumps verifies that the value of a variable after a loop, a switch, a try statement
// or a jump is that of the paths that reach the place: a wrong value gets a counterexample, and
// its correct twin is proven.
func TestLoopsAndJumps(test *testing.T) {
	test.Parallel()
	expectCode(test, loopsAndJumpsWrongly, violatedCode)
	expectAccepted(test, loopsAndJumpsCorrectly)
}

// TestALoopThatIsLeftForAPlaceFurtherOut verifies that a throw, a return or a labelled continue in
// a loop does not hide the run in which the loop comes to its end.
func TestALoopThatIsLeftForAPlaceFurtherOut(test *testing.T) {
	test.Parallel()
	expectCode(test, leftInDoubt, unprovenCode)
}

// TestATupleHasItsElements verifies that no counterexample gives a tuple without an element.
func TestATupleHasItsElements(test *testing.T) {
	test.Parallel()
	expectCode(test, iteratedTuples, unprovenCode)
}

// TestAChangeThatIsNotFollowedGivesNoCounterexample verifies that a correct program whose array
// gets a length or an order that the prover does not work out is undecided, and not disproved.
func TestAChangeThatIsNotFollowedGivesNoCounterexample(test *testing.T) {
	test.Parallel()
	expectCode(test, changesNotFollowed, unprovenCode)
}

// TestTheCounterexampleOfALoopCondition verifies that the counterexample of an obligation in the
// condition of a do statement shows the iteration before it.
func TestTheCounterexampleOfALoopCondition(test *testing.T) {
	test.Parallel()

	messages := analyzeSource(test, `
function need(given: PositiveOrZeroNumber): boolean { return given > 5; }
export function f(): number {
  let index = 1;
  do { index = index - 2; } while (need(index));
  return index;
}
`)
	expectMessages(test, messages, violatedCode)

	if !strings.Contains(strings.Join(messages, "\n"), "after 1 iteration of the do...while loop") {
		test.Errorf("the message does not name the iteration:\n%s", strings.Join(messages, "\n"))
	}
}

// TestADecidedLoopIsRunOnce verifies that the code of a loop whose obligation its invariants prove
// is not run again: the number of queries does not grow with the ways to run it.
func TestADecidedLoopIsRunOnce(test *testing.T) {
	test.Parallel()

	const queriesOfOneRun = 5

	recorded := recordedAnalysis(test, `
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) { found = 1; }
  return found;
}
`)
	expectMessages(test, recorded.messages)
	expectQueries(test, recorded.queries, queriesOfOneRun)
}

// TestADoubtfulRunAsksLittle verifies that the iterations behind one that breaks the obligation in
// doubt are no more questions: a value that is not known makes all of them doubtful. Six of its 23
// questions are asked twice, because the one without sums is no proof.
func TestADoubtfulRunAsksLittle(test *testing.T) {
	test.Parallel()

	const queriesInDoubt = 29

	recorded := recordedAnalysis(test, `
export function f(list: PositiveOrZeroNumber[], numbers: number[]): void {
  list[0] = 2;
  for (const one of numbers) {
    const first: PositiveOrZeroNumber = list[0] ?? 0;
    list[0] = -1;
    void one; void first;
  }
}
`)
	expectMessages(test, recorded.messages, unprovenCode, violatedCode)
	expectQueries(test, recorded.queries, queriesInDoubt)
}

// TestTheSearchForMoreGivesUp verifies that the search for more candidates of a loop ends after
// some questions without an answer: each of them costs all of its steps, and loops in each other
// ask them again in every round.
func TestTheSearchForMoreGivesUp(test *testing.T) {
	test.Parallel()

	solver := wrappedSolver(test, "{ cat > /dev/null; echo unknown; }")
	analyzeWithSolver(test, `
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let low = 0; let high = 1;
  for (let outer = 0; outer < values.length; outer += 1) {
    for (let inner = 0; inner < 3; inner += 1) { low = low + 1; high = high + 1; }
  }
  return high - low - 1;
}
`, solver)

	limit := fmt.Sprintf("(set-option :rlimit %d)", settings.StrongerInvariantLimit)
	asked := slices.DeleteFunc(recordedQueries(test, solver), func(query string) bool {
		return !strings.Contains(query, limit)
	})
	expectQueries(test, asked, settings.MaximumUndecidedCandidates+singleRow)
}

// TestTheSearchForARunGivesUp verifies that a question about more iterations of a loop is not
// asked when z3 gave no answer about fewer of them: it is no smaller.
func TestTheSearchForARunGivesUp(test *testing.T) {
	test.Parallel()

	const queriesOfFewIterations = 3

	solver := wrappedSolver(test, "{ cat > /dev/null; echo unknown; }")
	analyzeWithSolver(test, `
export function f(values: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) { found = value; }
  return found;
}
`, solver)

	limit := fmt.Sprintf("(set-option :rlimit %d)", settings.UnrolledLimit)
	asked := slices.DeleteFunc(recordedQueries(test, solver), func(query string) bool {
		return !strings.Contains(query, limit)
	})
	expectQueries(test, asked, queriesOfFewIterations)
}
