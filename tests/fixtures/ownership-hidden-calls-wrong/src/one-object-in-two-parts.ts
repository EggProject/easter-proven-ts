import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Priced {
  price: PositiveOrZeroNumber;
}
function lower(pair: { first: Priced; second: { price: number } }): PositiveOrZeroNumber {
  pair.second.price = -1;
  return pair.first.price;
}
export function lowered(): PositiveOrZeroNumber {
  const item: Priced = { price: 1 };
  return lower({ first: item, second: item });
}
