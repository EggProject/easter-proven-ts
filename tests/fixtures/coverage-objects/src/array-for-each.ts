import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function last(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => {
    found = price;
  });
  return found;
}
export function lastWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found = 0;
  prices.forEach((price: PositiveOrZeroNumber): void => {
    found = -price - 1;
  });
  return found;
}
