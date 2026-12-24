import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function second(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length > 1 ? prices[1]! : 0;
}
export function secondWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[1]!;
}
