import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sameLength(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.reverse();
  return prices.length === before ? 1 : -1;
}
export function sameLengthWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const before = prices.length;
  prices.reverse();
  return prices.length === before ? -1 : 1;
}
