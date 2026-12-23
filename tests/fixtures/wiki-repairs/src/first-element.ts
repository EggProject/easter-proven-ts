import type { NonNegative } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly NonNegative[]): NonNegative {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}
