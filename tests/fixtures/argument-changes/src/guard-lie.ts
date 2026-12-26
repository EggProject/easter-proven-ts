import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function isNumber(value: unknown): value is number {
  return true;
}
function f(item: Item): void {
  const v: unknown = item;
  if (isNumber(v)) {
    const n = v;
    (n as unknown as Item).price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
