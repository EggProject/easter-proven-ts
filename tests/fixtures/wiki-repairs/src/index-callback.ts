import type { NonNegative } from "@easter-proven-ts/types";

export function halves(prices: readonly NonNegative[]): readonly NonNegative[] {
  const results: NonNegative[] = [];
  for (let index = 0; index < prices.length; index++) {
    results.push(prices[index] / 2);
  }
  return results;
}
