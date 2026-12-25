import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Priced = { readonly price: PositiveOrZeroNumber };

function doubled(price: number): number {
  return price * 2;
}
function priceOf(priced: Priced): number {
  return priced.price;
}
function lowered(item: { price: PositiveOrZeroNumber }): void {
  item.price = item.price / 2;
}

export function afterAPureCall(item: { price: PositiveOrZeroNumber }, other: Priced): PositiveOrZeroNumber {
  const before = item.price;
  doubled(other.price);
  return before - item.price;
}
export function afterAChangeWrong(item: { price: PositiveOrZeroNumber }): PositiveOrZeroNumber {
  const before = item.price;
  lowered(item);
  return item.price - before;
}
export function afterAGetterWrong(item: { price: number }, other: Priced): PositiveOrZeroNumber {
  if (!(item.price >= 0 && item.price < 9)) {
    return 0;
  }
  priceOf(other);
  return item.price;
}
