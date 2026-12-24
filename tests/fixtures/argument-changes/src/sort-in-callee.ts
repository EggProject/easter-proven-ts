import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: number;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(items: Item[]): void {
  items.sort((a: Item, b: Item): number => {
    a.price = 0;
    b.price = 0;
    return 0;
  });
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f([item, { price: 1 }]);
  return item.price - 5;
}
