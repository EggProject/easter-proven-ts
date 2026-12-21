import type { NonNegative } from "@easter-proven-ts/types";

export class Limits {
  static lowest: NonNegative = 0;

  static {
    Limits.lowest = 1;
  }
}

export function lowest(): NonNegative {
  return Limits.lowest;
}
