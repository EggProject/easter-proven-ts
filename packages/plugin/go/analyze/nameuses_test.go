package analyze_test

import "testing"

// TestAFunctionCalledInParenthesesUsesWhatItCaptures verifies that a local
// function that is only called, also in parentheses or beside its type, uses what
// it captures during the call: it neither takes it nor may use it after it was
// given away.
func TestAFunctionCalledInParenthesesUsesWhatItCaptures(test *testing.T) {
	test.Parallel()
	expectReported(test, `
=== used after the value was given away
let kept: Item = { price: 1 };
export function run(price: PositiveOrZeroNumber): void {
  const item: Item = { price };
  function lower(): void { item.price = 2; }
  kept = item;
  (lower)();
}
export function reset(): void { kept.price = 1; }
=== changed during the call
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const plain: Plain = { price };
  function lower(): void { plain.price = -1; }
  (lower)();
  return plain.price;
}
`)
	expectAccepted(test, `
=== a write after the call
export function run(price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  function read(): number { return item.price; }
  const seen: ReturnType<typeof read> = (read)();
  item.price = 2;
  return seen > 1 ? item.price : 0;
}
`)
}
