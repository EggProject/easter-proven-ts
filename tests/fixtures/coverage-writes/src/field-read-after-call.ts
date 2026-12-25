import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Priced = { readonly price: PositiveOrZeroNumber };
type Costing = { readonly cost: number };

function doubled(priced: Priced): number {
  return priced.price * 2;
}
function lowered(item: Item): void {
  item.price = item.price / 2;
}
function costOf(costing: Costing): number {
  return costing.cost;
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
export function afterAGetterWrong(item: { price: number }): PositiveOrZeroNumber {
  const lowering: Costing = {
    get cost(): number {
      item.price = -1;
      return 1;
    },
  };
  if (!(item.price >= 0 && item.price < 9)) {
    return 0;
  }
  costOf(lowering);
  return item.price;
}
