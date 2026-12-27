import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Priced = { readonly price: PositiveOrZeroNumber };
function doubled(priced: Priced): number {
  return priced.price * 2;
}
function lowered(item: Item): void {
  item.price = item.price / 2;
}

export function changed(item: Item, other: Priced): PositiveOrZeroNumber {
  const before = item.price;
  doubled(other);
  return before - item.price;
}
export function changedWrong(item: Item, other: Priced): PositiveOrZeroNumber {
  const before = item.price;
  doubled(other);
  return before - item.price - 1;
}
export function afterAChangeWrong(item: Item): PositiveOrZeroNumber {
  const before = item.price;
  lowered(item);
  return item.price - before;
}
