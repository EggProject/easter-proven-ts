import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Math.max(0, ...prices);
}
