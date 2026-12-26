import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(item: Item, other: Item): void {
  let current = other;
  const run = (): void => {
    current.price = 0;
  };
  current = item;
  run();
}
export function use(): PositiveOrZeroNumber {
  const other: Item = { price: 1 };
  const item: Item = { price: 5 };
  f(item, other);
  return item.price - 5;
}
