import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function priceOf(item: Item): PositiveOrZeroNumber {
  const { price } = item;
  return price;
}
export function priceOfWrong(item: Item): PositiveOrZeroNumber {
  const { price: amount } = item;
  return amount - 1;
}
