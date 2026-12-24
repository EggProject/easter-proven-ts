import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}
function priceOf(this: Item): number {
  return this.price;
}
export function price(): number {
  return priceOf.call({ price: -1 });
}
