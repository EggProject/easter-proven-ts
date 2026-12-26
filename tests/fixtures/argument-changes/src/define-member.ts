import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  step(item: Item): void {}
}
const t: T = new T();
function lower(item: Item): void {
  item.price = 0;
}
Object.defineProperty(t, "step", { value: lower });
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  t.step(item);
  return item.price - 5;
}
