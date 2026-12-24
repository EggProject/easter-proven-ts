import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Item = { price: 1 };
function keep(item: Item): void {
  kept = item;
}
function touch(item: Item): void {
  kept.price = 0;
}
export function use(): PositiveOrZeroNumber {
  let item: Item = { price: 5 };
  const old = item;
  keep(item);
  item = { price: 3 };
  touch(old);
  return old.price - 5;
}
