import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function clear(items: Item[], other: Item[]): void {
  items[0]!.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const own: Item[] = [item];
  const all: Item[] = [...own];
  clear(all, own);
  return item.price - 5;
}
