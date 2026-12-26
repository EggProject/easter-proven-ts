import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item, other: Item): void {
  let current = other;
  outer: for (const index of [1, 2]) {
    for (const inner of [1, 2]) {
      if (inner === 2) {
        current = item;
        continue outer;
      }
    }
  }
  current.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const other: Item = { price: 1 };
  f(item, other);
  return item.price - 5;
}
