import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function last(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices.pop();
  return price === undefined ? 0 : price;
}
export function lastWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const price = prices.pop();
  return price === undefined ? -1 : price;
}
