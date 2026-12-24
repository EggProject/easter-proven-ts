import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

abstract class Item {
  abstract readonly price: PositiveOrZeroNumber;
  read(): PositiveOrZeroNumber {
    return this.price;
  }
}
export class Tea extends Item {
  readonly price: PositiveOrZeroNumber = 1;
}
