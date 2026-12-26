package analyze_test

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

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
	const mostMemory = 600_000_000

	used := allocated(test, `
interface Grow<Value extends string> { readonly text: Value; readonly next: Grow<`+"`${Value}${Value}`"+`> }
declare function send(value: Grow<"ab">): Grow<"ab">;
export function pass(list: Grow<"ab">[]): Grow<"ab"> | undefined {
  if (list.length > 5) { return send(list[0]!); }
  return list.find((one: Grow<"ab">): boolean => one.text === "ab");
}
`)
	if used > mostMemory {
		test.Errorf("the analysis allocates %d bytes", used)
	}
}
