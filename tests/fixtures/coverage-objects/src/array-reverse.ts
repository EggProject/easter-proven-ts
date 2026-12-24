import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function reversed(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.reverse();
  return prices.length;
}
export function reversedWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.reverse();
  return prices.length - 1;
}
