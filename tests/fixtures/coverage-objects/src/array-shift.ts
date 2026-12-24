import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices.shift();
  return price === undefined ? 0 : price;
}
export function firstWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices.shift();
  return price === undefined ? -1 : price;
}
