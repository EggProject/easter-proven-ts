import type { NonNegative } from "@easter-proven-ts/types";

export function add(left: NonNegative, right: NonNegative): NonNegative {
  const sum = left + right;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
