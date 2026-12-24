import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function visited(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let count = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => {
    count = price;
  });
  return count;
}
export function visitedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let count = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => {
    count = price - 1;
  });
  return count;
}
