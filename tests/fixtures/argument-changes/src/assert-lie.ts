import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function assertNumber(value: unknown): asserts value is number {}
function lower(n: number): void {
  (n as unknown as Item).price = 0;
}
function f(item: Item): void {
  const v: unknown = item;
  assertNumber(v);
  lower(v);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
