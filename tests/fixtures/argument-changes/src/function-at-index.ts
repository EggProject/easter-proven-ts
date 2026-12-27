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
const calls = [(given: Item): void => {}];
calls.unshift(lower);
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  calls.at(0)!(item);
  return item.price - 5;
}
