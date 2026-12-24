import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function priceOf(item: Item): PositiveOrZeroNumber {
  return item.price;
}
export function priceOfWrong(item: Item): PositiveOrZeroNumber {
  return item.price - 1;
}
