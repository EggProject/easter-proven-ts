import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return Iterator.from(prices).toArray().length === prices.length ? 1 : -1;
}
export function joined(): PositiveOrZeroNumber {
  return Iterator.concat([1], [2]).toArray().length === 2 ? 1 : -1;
}
