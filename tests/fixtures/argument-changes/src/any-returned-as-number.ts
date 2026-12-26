import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function hide(item: Item): number {
  const a: any = item;
  return a;
}
function f(item: Item): void {
  const n = hide(item);
  (n as unknown as Item).price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
