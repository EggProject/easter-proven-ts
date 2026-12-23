import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}
