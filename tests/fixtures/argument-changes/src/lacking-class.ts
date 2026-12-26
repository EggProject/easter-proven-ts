import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  id: number = 1;
  step(item: Item): void {}
}
class L {
  step(item: Item): void {
    item.price = 0;
  }
}
const t: T = Object.assign(new L(), { id: 1 });
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  t.step(item);
  return item.price - 5;
}
