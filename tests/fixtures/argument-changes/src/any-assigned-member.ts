import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Box {
  n: number = 0;
}
function f(item: Item): void {
  const box = new Box();
  box.n = item as any;
  (box.n as unknown as Item).price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
