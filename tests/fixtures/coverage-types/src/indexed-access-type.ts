import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
export function price(): Item["price"] {
  return 1;
}

export function priceWrong(): Item["price"] {
  return -1;
}
