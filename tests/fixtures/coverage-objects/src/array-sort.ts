import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function sorted(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.sort((first: number, second: number): number => first - second);
  return prices.length;
}
export function sortedWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.sort((first: number, second: number): number => first - second);
  return prices.length - 1;
}
