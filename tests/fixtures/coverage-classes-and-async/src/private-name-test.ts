import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  #price: PositiveOrZeroNumber = 1;
  static priceOf(value: object): PositiveOrZeroNumber {
    return #price in value ? value.#price : 0;
  }
}
