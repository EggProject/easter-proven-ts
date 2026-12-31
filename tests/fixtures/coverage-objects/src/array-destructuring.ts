import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function first(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const [price] = prices;
  return price === undefined ? 0 : price;
}
export function firstWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const [, price] = prices;
  return price === undefined ? -1 : price;
}
export function absentWrong(prices: readonly number[]): PositiveOrZeroNumber {
  const [first] = prices;
  return first === undefined ? -1 : 1;
}
