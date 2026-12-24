import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function copied(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.copyWithin(0, 1);
  return prices.length;
}
export function copiedWrong(prices: PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  prices.copyWithin(0, 1);
  return prices.length - 1;
}
