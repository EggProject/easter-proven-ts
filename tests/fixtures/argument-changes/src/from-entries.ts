import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): void {
  item.price = 0;
}
interface S {
  step(item: Item): void;
}
class T {
  step(item: Item): void {}
}
const t = Object.fromEntries([["step", lower]]) as unknown as T;
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  t.step(item);
  return item.price - 5;
}
