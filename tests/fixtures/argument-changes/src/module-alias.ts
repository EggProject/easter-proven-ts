import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
type Priced = { readonly price: PositiveOrZeroNumber };
export function control(): PositiveOrZeroNumber {
  return -1;
}
const shared: Item = { price: 5 };
const view: Item = shared;
function lower(): void {
  view.price = 0;
}
function f(item: Priced): PositiveOrZeroNumber {
  if (item.price !== 5) {
    return 0;
  }
  lower();
  return item.price - 5;
}
export function use(): PositiveOrZeroNumber {
  return f(shared);
}
