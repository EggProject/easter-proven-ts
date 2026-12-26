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
  set item(item: Item) {
    item.price = 1;
  }
}
class L extends T {
  override set item(item: Loose) {
    item.price = -5;
  }
}
const t: T = new L();
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  t.item = item;
  return item.price;
}
