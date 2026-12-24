import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function large(prices: readonly number[]): PositiveOrZeroNumber {
  const found = prices.find((price: number): boolean => Number.isFinite(price) && price > 100);
  return found === undefined ? 0 : found;
}
export function largeWrong(prices: readonly number[]): PositiveOrZeroNumber {
  const found = prices.find((price: number): boolean => price > 100);
  return found === undefined ? 0 : found;
}
