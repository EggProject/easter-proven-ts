import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function keep(item: Item): void {
  (globalThis as any).kept = item;
}
function touch(item: Item): void {
  (globalThis as any).kept.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  keep(item);
  touch(item);
  return item.price - 5;
}
