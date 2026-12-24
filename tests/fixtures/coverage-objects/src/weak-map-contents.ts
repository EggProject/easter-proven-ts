import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(key: object, prices: WeakMap<object, PositiveOrZeroNumber>): PositiveOrZeroNumber {
  const price = prices.get(key);
  return price === undefined || !prices.has(key) ? 0 : price;
}
export function known(key: object): PositiveOrZeroNumber {
  const prices = new WeakMap<object, PositiveOrZeroNumber>();
  prices.delete(key);
  return prices.getOrInsert(key, 1) + prices.getOrInsertComputed(key, (): PositiveOrZeroNumber => 1);
}
