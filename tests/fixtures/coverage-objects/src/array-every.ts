import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  return prices.every((each: number): boolean => Number.isFinite(each) && each >= 0) && price !== undefined ? price : 0;
}
export function firstWrong(prices: readonly number[]): PositiveOrZeroNumber {
  const price = prices[0];
  return prices.every((each: number): boolean => each >= 0) && price !== undefined ? price : 0;
}
