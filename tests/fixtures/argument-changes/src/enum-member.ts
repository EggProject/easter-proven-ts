import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item): void {
  const all: Item[] = [item];
  all.forEach((value: Item, index: number, list: Item[]): void => {
    list[0]!.price = 0;
  });
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
