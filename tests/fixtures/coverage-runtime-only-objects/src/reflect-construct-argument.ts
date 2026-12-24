import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: number;
  constructor(price: PositiveOrZeroNumber) {
    this.price = price;
  }
}
export function made(): Item {
  return Reflect.construct(Item, [-1]);
}
