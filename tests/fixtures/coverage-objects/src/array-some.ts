import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.some((each: number): boolean => each > 0) ? prices.length - 1 : 0;
}
export function countedWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.some((each: number): boolean => each > 0) ? prices.length - 2 : 0;
}
