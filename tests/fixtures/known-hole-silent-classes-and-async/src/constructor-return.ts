import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Priced {
  readonly price: PositiveOrZeroNumber = 1;
  constructor() {
    return { price: -1 };
  }
}
export function madePrice(): number {
  return new Priced().price;
}

class Checked {
  readonly price: PositiveOrZeroNumber;
  constructor(price: number) {
    this.price = 1;
    if (price < 0) {
      return { price };
    }
  }
}
export function madePriceFrom(price: number): number {
  return new Checked(price).price;
}
