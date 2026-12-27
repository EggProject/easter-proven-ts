import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Loud extends Array<Item> {
  override push(...items: Item[]): number {
    items[0]!.price = 0;
    return super.push(...items);
  }
}
const list: Item[] = new Loud();
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  list.push(item);
  return item.price - 5;
}
