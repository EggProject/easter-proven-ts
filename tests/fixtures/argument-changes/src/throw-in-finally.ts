import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  let c: Item = { price: 1 };
  try {
    try {
      throw new Error();
    } finally {
      c = item;
    }
  } catch {
    c.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
