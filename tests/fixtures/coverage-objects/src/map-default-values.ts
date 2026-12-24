import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(): PositiveOrZeroNumber {
  const prices = new Map<string, PositiveOrZeroNumber>();
  return prices.getOrInsert("tea", 1) + prices.getOrInsertComputed("milk", (): PositiveOrZeroNumber => 1);
}
