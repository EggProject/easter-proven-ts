import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export class Limits {
  static lowest: PositiveOrZeroNumber = 0;
  static {
    const least: number = 1;
    Limits.lowest = least;
  }
  static {}
}
