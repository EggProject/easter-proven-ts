import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price: number;
  count: number;
}

export function countOf(spare: Priced | undefined): PositiveOrZeroNumber {
  const own: Priced = { price: 1, count: 1 };
  const chosen: Priced = spare ?? own;
  const before: PositiveOrZeroNumber = own.price;
  chosen.price = -1;
  return before;
}

export function priceOfWrong(spare: Priced | undefined): PositiveOrZeroNumber {
  const own: Priced = { price: 1, count: 1 };
  const chosen: Priced = spare ?? own;
  chosen.price = -1;
  return own.price;
}
