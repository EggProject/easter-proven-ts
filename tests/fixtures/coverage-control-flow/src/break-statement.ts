import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstLarge(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price > 100) {
      found = price;
      break;
    }
  }
  return found;
}
