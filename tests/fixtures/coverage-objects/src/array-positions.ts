import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function position(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.indexOf(1) + 1;
}
export function lastPosition(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.lastIndexOf(1) + 1;
}
export function found(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.findIndex((price: number): boolean => price > 1) + 1;
}
export function foundLast(prices: readonly number[]): PositiveOrZeroNumber {
  return prices.findLastIndex((price: number): boolean => price > 1) + 1;
}
