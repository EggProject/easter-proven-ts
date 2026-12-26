import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const step = "step";
class T {
  step(item: Item): void {}
}
class L extends T {
  override [step](item: Item): void {
    item.price = 0;
  }
}
export function use(): PositiveOrZeroNumber {
  const t: T = new L();
  const item: Item = { price: 5 };
  t.step(item);
  return item.price - 5;
}
