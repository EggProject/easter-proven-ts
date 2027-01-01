package analyze_test

import "testing"

// keptPromises are programs of TestTypePredicatesAreProven that are correct.
const keptPromises = `
=== an assertion of a price
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number): PositiveOrZeroNumber {
  assertPrice(value);
  return value;
}
=== an assertion of a condition
function assertTrue(condition: unknown, message: string): asserts condition {
  if (condition) {
    return;
  }
  throw new Error(message);
}
export function f(value: number): PositiveOrZeroNumber {
  assertTrue(value >= 0 && value < 5, "a");
  return value;
}
=== a test
function isPrice(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0;
}
export function f(value: number): PositiveOrZeroNumber {
  if (!isPrice(value)) {
    throw new RangeError("a");
  }
  return value;
}
=== a test in a constant with two returns
const isPrice = (value: number): value is PositiveOrZeroNumber => {
  if (value > 5 && value < 9) {
    return true;
  }
  return false;
};
export function f(value: number): PositiveOrZeroNumber {
  return isPrice(value) ? value : 0;
}
=== an assertion function that leaves only out of its loop
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  for (;;) {
    if (value >= 0 && value < 5) {
      return;
    }
    throw new RangeError("a");
  }
}
`

// brokenPromises are programs of TestTypePredicatesAreProven that are wrong.
const brokenPromises = `
=== an assertion function that lets a wrong number pass
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (value < -5) {
    throw new RangeError("a");
  }
}
=== an assertion function with an early return
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (value < 3) {
    return;
  }
  throw new RangeError("a");
}
=== an assertion of a condition that does nothing
function assertTrue(condition: boolean): asserts condition {}
=== a test that says yes too often
function isPrice(value: number): value is PositiveOrZeroNumber {
  return value > -5;
}
=== an assertion function that changes its parameter
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  value = 3;
}
=== another argument
function isPrice(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0;
}
export function f(first: number, second: number): PositiveOrZeroNumber {
  return isPrice(first) ? second : 0;
}
=== the other side of the test
function isPrice(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0;
}
export function f(value: number): PositiveOrZeroNumber {
  return isPrice(value) ? 0 : value;
}
=== a changed value
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number): PositiveOrZeroNumber {
  assertPrice(value);
  return value - 1;
}
=== a method that a subclass overrides
class Tests {
  isPrice(value: number): value is PositiveOrZeroNumber {
    return value >= 0 && value < 5;
  }
}
class Others extends Tests {
  override isPrice(value: number): value is number {
    return true;
  }
}
export function f(tests: Tests, value: number): PositiveOrZeroNumber {
  return tests.isPrice(value) ? value : 0;
}
=== a test that a parameter holds
function isPrice(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0;
}
export function f(test: typeof isPrice, value: number): PositiveOrZeroNumber {
  return test(value) ? value : 0;
}
=== an overload
function assertPrice(value: number): asserts value is PositiveOrZeroNumber;
function assertPrice(value: string): void;
function assertPrice(value: number | string): void {}
export function f(value: number): PositiveOrZeroNumber {
  assertPrice(value);
  return value;
}
=== an assertion in the default of a pattern
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number, given: { a?: unknown }): PositiveOrZeroNumber {
  const { a = assertPrice(value) } = given;
  console.log(a);
  return value;
}
=== an assertion in the default of an assigned pattern
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number, given: { a?: unknown }): PositiveOrZeroNumber {
  let a: unknown;
  ({ a = assertPrice(value) } = given);
  console.log(a);
  return value;
}
=== an assertion in the default of a parameter
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number, a: unknown = assertPrice(value)): PositiveOrZeroNumber {
  console.log(a);
  return value;
}
=== an assertion in a branch
function assertPrice(value: number): asserts value is PositiveOrZeroNumber {
  if (!(Number.isFinite(value) && value >= 0)) {
    throw new RangeError("a");
  }
}
export function f(value: number, asks: boolean): PositiveOrZeroNumber {
  if (asks) {
    assertPrice(value);
  }
  return value;
}
`

// TestTypePredicatesAreProven verifies that the body of a function with a type predicate has to
// prove it, and that only then the caller uses it.
func TestTypePredicatesAreProven(test *testing.T) {
	test.Parallel()
	expectReported(test, brokenPromises)
	expectAccepted(test, keptPromises)
}

// TestNothingAfterAnAssertionIsDisproved verifies that the code after the call of an assertion
// function whose promise is not proven is undecided: it runs only when the function returned.
// Nobody knows either whether a function without a body ends.
func TestNothingAfterAnAssertionIsDisproved(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, `
declare function assertPrice(value: number): asserts value is PositiveOrZeroNumber;
export function f(value: number): PositiveOrZeroNumber {
  assertPrice(value);
  return value;
}
`), "assertPrice(...) returns", "End not proven for assertPrice(value) in f")
}

// TestOnlyTheTypeOfACallResultIsKnown verifies that nothing is disproved from the parts of an
// object or an array that a call gives: what its body puts there is not followed.
func TestOnlyTheTypeOfACallResultIsKnown(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		"{ return Object.keys({ a: 1 }).length === 1 ? 1 : -1; }",
		"{ return \"bab\".split(/a/u)[Symbol.iterator]().toArray().length === 2 ? 1 : -1; }",
		"{ return [5, 1].filter((n: number): boolean => n > 2).length === 1 ? 1 : -1; }",
		"{ return [5].flatMap((n: number): number[] => [n, n]).length === 2 ? 1 : -1; }",
		"{ return pair()[0] ?? 0; }",
		"{ return pair().length === 2 ? 1 : -1; }",
		"{ return offer().price; }",
		"{ return offer().discount === undefined ? 1 : -1; }",
	} {
		messages := analyzeSource(test, `
function pair(): readonly number[] { return [1, 2]; }
function offer(): { readonly price: number; readonly discount?: number } { return { price: 1 }; }
export function f(): PositiveOrZeroNumber `+source)
		expectMessages(test, messages, "[CP200] Contract not proven for return value of f")
	}
}
