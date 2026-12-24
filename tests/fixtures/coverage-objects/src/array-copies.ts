import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sorted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.toSorted();
}
export function reversed(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.toReversed();
}
export function spliced(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return prices.toSpliced(0, 1);
}
