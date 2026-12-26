import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
const shared: Item = { price: 5 };
function touch(item: Item): void {
  shared.price = 0;
}
function f(item: Item): PositiveOrZeroNumber {
  if (item.price !== 5) {
    return 0;
  }
  touch(item);
  return item.price - 5;
}
export function use(): PositiveOrZeroNumber {
  return f(shared);
}
