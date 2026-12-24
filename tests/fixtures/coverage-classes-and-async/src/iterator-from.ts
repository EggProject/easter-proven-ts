import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Iterator.from(prices).toArray().length + Iterator.concat(prices, prices).toArray().length;
}
export function countedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Iterator.from(prices).toArray().length - 1;
}
