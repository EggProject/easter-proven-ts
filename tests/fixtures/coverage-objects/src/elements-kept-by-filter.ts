import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byFilter(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.filter((price: number): boolean => price === 5).length === 0 ? -1 : 1;
}
export function byFilterWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.filter((price: number): boolean => price === 5).length === 1 ? -1 : 1;
}
