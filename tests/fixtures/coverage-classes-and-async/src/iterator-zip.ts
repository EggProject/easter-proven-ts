import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Iterator.zip([prices, prices]).toArray().length + Iterator.zipKeyed({ first: prices }).toArray().length;
}
export function countedWrong(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return Iterator.zip([prices, prices]).toArray().length - 1;
}
