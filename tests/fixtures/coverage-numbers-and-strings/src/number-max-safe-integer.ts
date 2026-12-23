import type { PositiveInteger } from "@easter-proven-ts/types";

export function limitedQuantity(value: number): PositiveInteger {
  if (!Number.isInteger(value) || value <= 0 || value > Number.MAX_SAFE_INTEGER) {
    throw new RangeError("not a quantity");
  }
  return value;
}
