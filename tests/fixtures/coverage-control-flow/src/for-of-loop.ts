import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    found = Math.max(found, price);
  }
  return found;
}
export function largestWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    found = Math.min(-1, price);
  }
  return found;
}
