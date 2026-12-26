import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function lower(item: Item): void {
  item.price = 0;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const bound = lower.bind(undefined, item);
  bound();
  return item.price - 5;
}
