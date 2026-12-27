import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  let c: Item = { price: 1 };
  a: {
    c = item;
    if (c.price > 0) {
      break a;
    }
    c = { price: 2 };
  }
  c.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
