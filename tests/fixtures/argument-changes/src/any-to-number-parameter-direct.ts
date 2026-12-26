import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(n: number): void {
  (n as unknown as Item).price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const a: any = item;
  lower(a);
  return item.price - 5;
}
