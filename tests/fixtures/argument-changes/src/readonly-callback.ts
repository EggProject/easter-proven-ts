import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item {
  price: PositiveOrZeroNumber;
}
type Priced = { readonly price: PositiveOrZeroNumber };
export function control(): PositiveOrZeroNumber {
  return -1;
}
function apply(take: (item: Priced) => void): PositiveOrZeroNumber {
  const item: Item = { price: 5 };
  take(item);
  return item.price - 5;
}
export function use(): PositiveOrZeroNumber {
  return apply((item: Item): void => {
    item.price = 0;
  });
}
