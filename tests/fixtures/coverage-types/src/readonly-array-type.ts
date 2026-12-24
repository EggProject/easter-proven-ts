import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices[0];
  return price === undefined ? 0 : price;
}
export function firstWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices[0];
  return price === undefined ? 0 : price - 1;
}
