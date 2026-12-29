import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export class Limits {
  static lowest: PositiveOrZeroNumber = 0;
  static {
    this.lowest = -1;
  }
}
