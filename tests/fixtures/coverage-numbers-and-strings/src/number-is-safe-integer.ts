import type { PositiveInteger } from "@easter-proven-ts/types";

export function quantityFrom(value: number): PositiveInteger {
  if (!Number.isSafeInteger(value) || value <= 0) {
    throw new RangeError("not a quantity");
  }
  return value;
}
