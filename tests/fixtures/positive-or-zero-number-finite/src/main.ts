import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// PositiveOrZeroNumber is a finite real number >= 0: Infinity and NaN are not
// PositiveOrZeroNumber, so Infinity - Infinity (NaN) cannot happen here.
export function subtract(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return left >= right ? left - right : 0;
}

// The sum of two finite numbers can overflow to Infinity.
export function add(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return left + right;
}

// Guarding the overflow proves the sum.
export function addGuarded(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const sum = left + right;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
