package analyze_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const allocatesTooMuch = "the analysis allocates %d bytes"

// TestALargeTypeCrossesTheBorderByItsParts verifies that an object of a type
// with many parts lets code outside the project replace only the methods of
// these parts. The search ended after 100 types, and then every method counted
// as replaced.
func TestALargeTypeCrossesTheBorderByItsParts(test *testing.T) {
	test.Parallel()

	const parts = 150

	messages := analyzeSource(test, typeOfParts("Part%d", parts)+`
declare function send(wide: Wide): void;
class Counter { count: number = 0; next(): number { return 1; } }
type Wide = ReturnType<typeof computed>;
export function run(wide: Wide, item: { price: number }, counter: Counter): PositiveOrZeroNumber {
  send(wide);
  if (item.price !== 5) { return 0; }
  counter.next();
  return item.price - 5;
}
`)
	if len(messages) != settings.EmptyLength {
		test.Errorf("a correct program has mistakes: %q", messages)
	}
}

// TestATypeThatGrowsEndsEverySearch verifies that the searches of the ownership
// rules end in a type that makes a longer text at every step.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestATypeThatGrowsEndsEverySearch(test *testing.T) {
	const mostMemory = 1_000_000_000

	used := allocated(test, `
interface Grow<Value extends string> { readonly text: Value; readonly next: Grow<`+"`${Value}${Value}`"+`> }
declare function send(value: Grow<"ab">): Grow<"ab">;
export function pass(list: Grow<"ab">[]): Grow<"ab"> | undefined {
  if (list.length > 5) { return send(list[0]!); }
  return list.find((one: Grow<"ab">): boolean => one.text === "ab");
}
`)
	if used > mostMemory {
		test.Errorf(allocatesTooMuch, used)
	}
}

// TestAnEndlessTypeIsLeftEarlyAtEveryCall verifies that a project can use a type
// whose type arguments stand in one another without an end at many calls. The
// analysis took 2.6 GB when each search in it went on for 10,000 types.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAnEndlessTypeIsLeftEarlyAtEveryCall(test *testing.T) {
	const (
		calls      = 100
		mostMemory = 100_000_000
	)

	var text strings.Builder

	text.WriteString(`
interface Pipe<Value> {
  readonly value: Value; readonly nested: Pipe<Pipe<Value>>;
  map<Next>(step: (value: Value) => Next): Pipe<Next>;
}
`)

	for call := range calls {
		fmt.Fprintf(&text, `interface Part%[1]d { readonly part%[1]d: number }
export function use%[1]d(pipe: Pipe<Part%[1]d>): number {
  return pipe.map((value: Part%[1]d): number => value.part%[1]d).value;
}
`, call)
	}

	if used := allocated(test, text.String()); used > mostMemory {
		test.Errorf(allocatesTooMuch, used)
	}
}

// TestBothSidesOfAComparisonHaveALimit verifies that the comparison of a type
// that gives itself with one that is longer at every step ends early.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestBothSidesOfAComparisonHaveALimit(test *testing.T) {
	const mostMemory = 600_000_000

	used := allocated(test, hiddenFunction+`
interface Same { (): Same }
interface Grow<Value extends unknown[]> { (): Grow<[...Value, 1]> }
declare function pass(value: Grow<[]>): void;
export function take(value: Same): void { pass(value); }
`)
	if used > mostMemory {
		test.Errorf(allocatesTooMuch, used)
	}
}

// TestAPartOfATypeCanHaveNoEnd verifies that the analysis ends early at an alias
// whose type argument is an array of the alias: each of them is a new type. It
// took 1.4 GB.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAPartOfATypeCanHaveNoEnd(test *testing.T) {
	const mostMemory = 100_000_000

	used := allocated(test, `
type Nest<Value> = Value | Nest<Value[]>[];
declare function send(value: Nest<string>): void;
export function pass(value: Nest<string>): void { send(value); }
`)
	if used > mostMemory {
		test.Errorf(allocatesTooMuch, used)
	}
}
