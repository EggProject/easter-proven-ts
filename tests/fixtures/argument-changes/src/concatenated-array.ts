import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(items: Item[]): void {
  const all = ([] as Item[]).concat(items);
  all[0]!.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f([item]);
  return item.price - 5;
}
