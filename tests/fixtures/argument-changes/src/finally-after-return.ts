import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item, other: Item, first: boolean): void {
  let current = other;
  try {
    if (first) {
      current = item;
      return;
    }
  } finally {
    current.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const other: Item = { price: 1 };
  f(item, other, true);
  return item.price - 5;
}
