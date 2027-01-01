import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly number[]): PositiveOrZeroNumber {
  return Iterator.zip([prices, prices]).toArray().length === prices.length ? 1 : -1;
}
export function countedByKey(): PositiveOrZeroNumber {
  return Iterator.zipKeyed({ first: [1] }).toArray().length === 1 ? 1 : -1;
}
