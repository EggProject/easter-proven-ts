import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
function priceOf(this: Item): PositiveOrZeroNumber {
  return this.price;
}
export function price(): PositiveOrZeroNumber {
  return priceOf.call({ price: 1 });
}
