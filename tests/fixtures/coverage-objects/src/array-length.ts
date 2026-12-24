import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.length;
}
export function countedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.length - 1;
}
