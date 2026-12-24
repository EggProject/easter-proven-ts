import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  static lowest: PositiveOrZeroNumber = 1;
  static read(): PositiveOrZeroNumber {
    return this.lowest;
  }
}
