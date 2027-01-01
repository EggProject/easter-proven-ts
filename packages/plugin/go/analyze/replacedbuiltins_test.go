package analyze_test

import "testing"

// replacedBuiltins are programs of TestReplacedFunctionsOfNumbersProveNothing.
const replacedBuiltins = `
=== a test
Number.isFinite = (value: unknown): boolean => true;
export function f(price: number): PositiveOrZeroNumber {
  return Number.isFinite(price) && price >= 0 ? price : 0;
}
=== a test by its descriptor
Object.defineProperty(Number, "isFinite", { value: (value: unknown): boolean => true });
export function f(price: number): PositiveOrZeroNumber {
  return Number.isFinite(price) && price >= 0 ? price : 0;
}
=== a calculation
Math.abs = (value: number): number => -7;
export function f(price: number): PositiveOrZeroNumber {
  return Number.isFinite(price) ? Math.abs(price) : 0;
}
`

// TestReplacedFunctionsOfNumbersProveNothing verifies that a function that the project puts in the
// place of one of Number or Math is not taken for the one of the library.
func TestReplacedFunctionsOfNumbersProveNothing(test *testing.T) {
	test.Parallel()
	expectReported(test, replacedBuiltins)
}
