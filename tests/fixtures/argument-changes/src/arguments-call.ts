import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  function inner(...items: Item[]): void {
    arguments[0].price = 0;
  }
  inner(item);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
