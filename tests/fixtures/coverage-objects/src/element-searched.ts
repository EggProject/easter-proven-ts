import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function byIncludes(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.includes(5) ? -1 : 1;
}
export function bySome(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.some((price: number): boolean => price === 5) ? -1 : 1;
}
export function byFind(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.find((price: number): boolean => price === 5) === undefined ? -1 : 1;
}
export function byIncludesWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.includes(5) ? 1 : -1;
}
export function bySomeWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && !prices.some((price: number): boolean => price === 5) ? 1 : -1;
}
export function byFindWrong(prices: readonly number[]): PositiveOrZeroNumber {
  return prices[0] === 5 && prices.find((price: number): boolean => price === 5) === undefined ? 1 : -1;
}
