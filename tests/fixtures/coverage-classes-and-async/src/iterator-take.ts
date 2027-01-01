import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.values().take(1).toArray().length <= 1 ? 1 : -1;
}
