import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
function baseOf(price: number): new () => object {
  return class {
    readonly price = price;
  };
}
export function wrong(item: Item): void {
  let last: number = 1;
  class Local extends baseOf((last = -1)) {}
  item.price = last;
}
export function correct(item: Item): void {
  let last: number = -1;
  class Local extends baseOf((last = 1)) {}
  item.price = last;
}
