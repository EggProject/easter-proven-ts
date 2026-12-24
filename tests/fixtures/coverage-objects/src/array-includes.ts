import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.includes(1) ? prices.length - 1 : 0;
}
export function countedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.includes(1) ? 0 : prices.length - 1;
}
