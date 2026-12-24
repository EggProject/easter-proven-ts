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
  const item: Item = { price: 5 };
  const other: Item = { price: 1 };
  let c = other;
  for (const i of [1, 2]) {
    if (i === 1) {
      c = item;
      break;
    }
  }
  keep(c);
  touch(item);
  return item.price - 5;
}
