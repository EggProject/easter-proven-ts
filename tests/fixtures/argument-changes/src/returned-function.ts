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
let first = true;
function choose() {
  if (first) {
    return lower;
  }
  return (given: Item): void => {};
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  choose()(item);
  return item.price - 5;
}
