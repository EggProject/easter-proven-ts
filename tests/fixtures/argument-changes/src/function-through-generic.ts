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
function pick<Value>(first: Value, second: Value): Value {
  return second;
}
const harmless = (given: Item): void => {};
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  pick(harmless, lower)(item);
  return item.price - 5;
}
