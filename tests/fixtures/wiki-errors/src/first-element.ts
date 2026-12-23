import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[0];
}
