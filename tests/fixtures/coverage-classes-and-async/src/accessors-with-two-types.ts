import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The price is set as a number and read as a text.
export class Item {
  #price: PositiveOrZeroNumber = 1;
  get price(): NonEmptyString {
    return `${this.#price} EUR`;
  }
  set price(value: PositiveOrZeroNumber) {
    this.#price = value;
  }
}

export function loweredWrong(item: Item): void {
  item.price = -1;
}

export function lowered(item: Item): void {
  item.price = 1;
}
