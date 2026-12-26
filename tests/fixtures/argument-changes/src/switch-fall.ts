import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item, kind: number): void {
  let c: Item = { price: 1 };
  switch (kind) {
    case 1:
      c = item;
    case 2:
      c.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item, 1);
  return item.price - 5;
}
