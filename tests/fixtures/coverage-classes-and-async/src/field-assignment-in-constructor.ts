import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  price: PositiveOrZeroNumber;
  constructor(price: number) {
    this.price = Number.isFinite(price) && price >= 0 ? price : 0;
  }
}
export class ItemWrong {
  price: PositiveOrZeroNumber;
  constructor(price: number) {
    this.price = price;
  }
}
