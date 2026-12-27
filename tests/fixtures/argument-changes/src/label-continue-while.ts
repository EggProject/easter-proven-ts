import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  let c: Item = { price: 1 };
  let i = 0;
  again: while (i < 3) {
    i++;
    if (i === 2) {
      c.price = 0;
    }
    c = item;
    continue again;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
