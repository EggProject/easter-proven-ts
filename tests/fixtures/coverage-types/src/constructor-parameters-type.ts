import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item {
  readonly price: PositiveOrZeroNumber;
  constructor(price: PositiveOrZeroNumber) {
    this.price = price;
  }
}
export function values(): ConstructorParameters<typeof Item> {
  return [-1];
}
