import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sameLength(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.sort((first: number, second: number): number => first - second);
  return prices.length === before ? 1 : -1;
}
export function sameLengthWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.sort((first: number, second: number): number => first - second);
  return prices.length === before ? -1 : 1;
}
