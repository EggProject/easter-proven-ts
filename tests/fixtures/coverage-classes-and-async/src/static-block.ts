import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Limits {
  static lowest: PositiveOrZeroNumber = 0;

  static {
    Limits.lowest = 1;
  }
}

export function lowest(): PositiveOrZeroNumber {
  return Limits.lowest;
}
export class WrongLimits {
  static lowest: PositiveOrZeroNumber = 0;

  static {
    WrongLimits.lowest = -1;
  }
}
