package analyze_test

import "testing"

// orderOfCodeWrongly are programs of TestCodeRunsInTheOrderOfTheLanguage that are wrong.
const orderOfCodeWrongly = `
=== a case value behind the default
const kept: Plain[] = [];
function keep(i: Item): number {
  kept.push(i);
  return 1;
}
function low(): void {
  for (const o of kept) {
    o.price = -1;
  }
}
export function f(k: number): PositiveOrZeroNumber {
  const i: Item = { price: 1 };
  switch (k) {
    default:
      low();
      return i.price;
    case keep(i):
      return 3;
  }
}
=== the object that is assigned to
type R = { p: PositiveOrZeroNumber };
export function f(r: R): void {
  let n = 1;
  ((n = -1), r).p = n;
}
=== the key that is assigned to
export function f(r: PositiveOrZeroNumber[]): void {
  let n = 1;
  r[((n = -1), 0)] = n;
}
=== an object given away in the target
const kept: Plain[] = [];
function keep(i: Item): number {
  kept.push(i);
  return 1;
}
function low(): number {
  for (const o of kept) {
    o.price = -1;
  }
  return 0;
}
type R = { p: PositiveOrZeroNumber };
export function f(r: R): void {
  const i: Item = { price: 1 };
  (keep(i), low(), r).p = i.price;
}
`

// orderOfCodeCorrectly are programs of TestCodeRunsInTheOrderOfTheLanguage that are correct.
const orderOfCodeCorrectly = `
=== the object of a compound assignment is evaluated once
type R = { p: PositiveOrZeroNumber };
export function f(r: R): PositiveOrZeroNumber {
  let n = 3;
  ((n = n - 2), r).p += 1;
  return n;
}
=== the object of an increment is evaluated once
type R = { p: PositiveOrZeroNumber };
export function f(r: R): number {
  let n = 3;
  const g = (x: PositiveOrZeroNumber): number => x;
  ((n = n - 2), r).p++;
  return g(n - 1);
}
`

// TestCodeRunsInTheOrderOfTheLanguage verifies that the values of all cases of a
// switch are evaluated before its default runs, and the object and the key of
// an assignment before its right side.
func TestCodeRunsInTheOrderOfTheLanguage(test *testing.T) {
	test.Parallel()
	expectReported(test, orderOfCodeWrongly)
	expectAccepted(test, orderOfCodeCorrectly)
}
