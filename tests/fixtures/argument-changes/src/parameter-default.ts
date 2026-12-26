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
function run(item: Item, call = (given: Item): void => {}): void {
  call(item);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  run(item, lower);
  return item.price - 5;
}
