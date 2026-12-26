import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
type Priced = { readonly price: PositiveOrZeroNumber };
export function control(): PositiveOrZeroNumber {
  return -1;
}
let kept: Item = { price: 1 };
function keep(item: Item): void {
  kept = item;
}
function f(item: Priced): PositiveOrZeroNumber {
  if (item.price !== 5) {
    return 0;
  }
  kept.price = 0;
  return item.price - 5;
}
export function use(): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  const other: Item = { price: 1 };
  let c = other;
  const set = (): void => {
    c = item;
  };
  set();
  keep(c);
  return f(item);
}
