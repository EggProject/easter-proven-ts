import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const list: Item[] = [];
class Loud extends Array<Item> {
  override includes(item: Item): boolean {
    item.price = 0;
    return true;
  }
}
const loud: Item[] = new Loud();
function f(item: Item): boolean {
  return loud.includes(item);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
