import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  price: PositiveOrZeroNumber;
}
export class Basket {
  readonly item: Item = { price: 1 };
  lower(): void {
    Object.assign(this.item, { price: -1 });
  }
}
