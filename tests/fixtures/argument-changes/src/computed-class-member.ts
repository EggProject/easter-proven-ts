import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
export function control(): PositiveOrZeroNumber {
  return -1;
}
function clear(item: Item): "a" {
  item.price = 0;
  return "a";
}
function f(item: Item): void {
  class Local {
    [clear(item)](): void {}
  }
  new Local();
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  f(item);
  return item.price - 5;
}
