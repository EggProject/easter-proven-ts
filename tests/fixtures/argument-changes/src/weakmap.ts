import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const store = new WeakMap<object, Item>();
const key = {};
function keep(item: Item): void {
  store.set(key, item);
}
function touch(item: Item): void {
  store.get(key)!.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  keep(item);
  touch(item);
  return item.price - 5;
}
