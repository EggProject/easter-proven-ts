import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function hold(item: Item): void {
  return item as any;
}
function f(item: Item): void {
  const v = hold(item);
  (v as unknown as Item).price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
