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
function harmless(given: Item): void {}
function run(call: typeof harmless, item: Item): void {
  call(item);
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  run(lower, item);
  return item.price - 5;
}
