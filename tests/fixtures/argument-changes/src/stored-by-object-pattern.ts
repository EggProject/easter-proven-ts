import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Item = { price: 1 };
function touch(item: Item): void {
  kept.price = 0;
}
function f(item: Item): void {
  ({ item: kept } = { item });
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  touch(item);
  return item.price - 5;
}
