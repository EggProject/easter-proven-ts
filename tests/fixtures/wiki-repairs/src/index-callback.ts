import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function halves(prices: readonly PositiveOrZeroNumber[]): readonly PositiveOrZeroNumber[] {
  const results: PositiveOrZeroNumber[] = [];
  for (let index = 0; index < prices.length; index++) {
    results.push(prices[index] / 2);
  }
  return results;
}
