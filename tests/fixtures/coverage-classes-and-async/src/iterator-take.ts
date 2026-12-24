import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.values().take(1).toArray().length;
}
export function countedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.values().take(1).toArray().length - 1;
}
