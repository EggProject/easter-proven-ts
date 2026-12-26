import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  step(item: Item): void {}
  other(item: Item): void {}
}
class L extends T {
  override step(item: Item): void {
    item.price = 0;
  }
}
const name = "other" as string as "other";
const key: "other" = JSON.parse(`"step"`) as "other";
export function use(): PositiveOrZeroNumber {
  const t: T = new L();
  const item: Item = { price: 5 };
  t[key](item);
  return item.price - 5;
}
