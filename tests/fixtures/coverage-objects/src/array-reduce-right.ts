import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduceRight((found: number, price: PositiveOrZeroNumber): number => Math.max(found, price), 0);
}
export function largestWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.reduceRight((_found: number, price: PositiveOrZeroNumber): number => price - 1, 0);
}
