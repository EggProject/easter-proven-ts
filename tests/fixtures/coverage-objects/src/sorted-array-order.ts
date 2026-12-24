import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function spread(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = prices.toSorted((first: number, second: number): number => first - second);
  const low = sorted[0];
  const high = sorted[1];
  return low === undefined || high === undefined ? 0 : high - low;
}
