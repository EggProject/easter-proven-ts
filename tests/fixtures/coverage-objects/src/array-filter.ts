import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function valid(prices: readonly number[]): PositiveOrZeroNumber[] {
  return prices.filter((price: number): boolean => Number.isFinite(price) && price >= 0);
}
export function validWrong(prices: readonly number[]): PositiveOrZeroNumber[] {
  return prices.filter((price: number): boolean => price >= 0);
}
