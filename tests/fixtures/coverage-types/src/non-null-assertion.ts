import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length > 0 ? prices[0]! : 0;
}

export function firstWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length > 0 ? prices[0]! - 1 : 0;
}
