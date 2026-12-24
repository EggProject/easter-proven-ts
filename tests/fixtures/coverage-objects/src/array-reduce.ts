import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduce((found: number, price: PositiveOrZeroNumber): number => Math.max(found, price), 0);
}
export function largestWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduce((_found: number, price: PositiveOrZeroNumber): number => price - 1, 0);
}
