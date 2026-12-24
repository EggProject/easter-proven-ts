import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: number;
  constructor(price: PositiveOrZeroNumber) {
    this.price = price;
  }
}
export function made(): Item {
  return new Item(1);
}
export function madeWrong(): Item {
  return new Item(-1);
}
