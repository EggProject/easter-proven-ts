import type { NonNegative } from "@easter-proven-ts/types";

// NonNegative is a finite real number >= 0: Infinity and NaN are not
// NonNegative, so Infinity - Infinity (NaN) cannot happen here.
export function subtract(left: NonNegative, right: NonNegative): NonNegative {
  return left >= right ? left - right : 0;
}

// The sum of two finite numbers can overflow to Infinity.
export function add(left: NonNegative, right: NonNegative): NonNegative {
  return left + right;
}

// Guarding the overflow proves the sum.
export function addGuarded(left: NonNegative, right: NonNegative): NonNegative {
  const sum = left + right;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
