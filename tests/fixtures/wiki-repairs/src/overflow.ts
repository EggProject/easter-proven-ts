import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function add(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const sum = left + right;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
