import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function large(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const found = prices.findLast((price: number): boolean => price > 100);
  return found === undefined ? 0 : found;
}
