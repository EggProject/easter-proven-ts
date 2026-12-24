import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function lastLarge(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price < 100) {
      continue;
    }
    found = price;
  }
  return found;
}
