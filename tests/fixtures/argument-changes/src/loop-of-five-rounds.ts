import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item, first: Item): void {
  let a = first;
  let b = first;
  let c = first;
  let d = first;
  for (const index of [1, 2, 3, 4, 5, 6]) {
    a.price = 0;
    a = b;
    b = c;
    c = d;
    d = item;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const other: Item = { price: 1 };
  f(item, other);
  return item.price - 5;
}
