import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copied(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber[] {
  return Array.from(prices);
}
