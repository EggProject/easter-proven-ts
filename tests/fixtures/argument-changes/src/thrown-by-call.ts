import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function t(item: Item): void {
  throw item;
}
function f(item: Item): void {
  try {
    t(item);
  } catch (caught) {
    (caught as Item).price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
