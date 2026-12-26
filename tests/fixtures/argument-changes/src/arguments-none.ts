import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function f(): void {
  arguments[0].price = 0;
}
const g = f as (item: Item) => void;
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  g(item);
  return item.price - 5;
}
