import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(this: Item): void {
  this.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f.call(item);
  return item.price - 5;
}
