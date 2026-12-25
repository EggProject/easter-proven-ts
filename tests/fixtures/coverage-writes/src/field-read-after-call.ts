import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Priced = { readonly price: PositiveOrZeroNumber };

function doubled(priced: Priced): number {
  return priced.price * 2;
}
function lowered(item: { price: PositiveOrZeroNumber }): void {
  item.price = item.price / 2;
}

export function afterAPureCall(item: { price: PositiveOrZeroNumber }, other: Priced): PositiveOrZeroNumber {
  const before = item.price;
  doubled(other);
  return before - item.price;
}
export function afterAChangeWrong(item: { price: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const before = item.price;
  lowered(item);
  return item.price - before;
}
