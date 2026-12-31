import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Priced {
  price: number;
}

export function other(isFirst: boolean): PositiveOrZeroNumber {
  const first: Priced = { price: 1 };
  const second: Priced = { price: 2 };
  const chosen: Priced = isFirst ? first : second;
  chosen.price = -1;
  return isFirst ? second.price : first.price;
}

export function sameWrong(isFirst: boolean): PositiveOrZeroNumber {
  const first: Priced = { price: 1 };
  const second: Priced = { price: 2 };
  const chosen: Priced = isFirst ? first : second;
  chosen.price = -1;
  return isFirst ? first.price : 1;
}
