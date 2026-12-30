import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  #price: number = 1;
  set price(value: PositiveOrZeroNumber) {
    this.#price = value;
  }
  get stored(): number {
    return this.#price;
  }
}
export function changed(): void {
  new Item().price = -1;
}
export function changedRight(): void {
  new Item().price = 1;
}
