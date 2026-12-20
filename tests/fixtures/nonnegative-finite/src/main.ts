import type { NonNegative } from "@ts-contracts/types";

// NonNegative is a finite real number >= 0: Infinity and NaN are not
// NonNegative, so Infinity - Infinity (NaN) cannot happen here.
export function sub(a: NonNegative, b: NonNegative): NonNegative {
  return a >= b ? a - b : 0;
}

// The sum of two finite numbers can overflow to Infinity.
export function add(a: NonNegative, b: NonNegative): NonNegative {
  return a + b;
}

// Guarding the overflow proves the sum.
export function addGuarded(a: NonNegative, b: NonNegative): NonNegative {
  const sum = a + b;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
