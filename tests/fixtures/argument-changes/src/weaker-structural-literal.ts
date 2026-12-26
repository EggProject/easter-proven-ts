import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item {
  price: PositiveOrZeroNumber;
}
interface Loose {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class T {
  step(item: Item): void {
    item.price = 1;
  }
}
const t: T = {
  step(item: Loose): void {
    item.price = -5;
  },
};
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  t.step(item);
  return item.price;
}
