import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstAbove(
  prices: readonly PositiveOrZeroNumber[],
  limit: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price > limit) {
      found = price;
      break;
    }
  }
  return found;
}
