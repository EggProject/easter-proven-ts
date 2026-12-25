import type { PositiveInteger } from "@easter-proven-ts/types";

export function quantityFrom(value: number): PositiveInteger {
  if (!Number.isSafeInteger(value) || value <= 0) {
    throw new RangeError("not a quantity");
  }
  return value;
}

export function quantityOr(value: number): PositiveInteger {
  return Number.isSafeInteger(value) && value > 0 ? value : 1;
}

export function quantityWrong(value: number): PositiveInteger {
  return Number.isSafeInteger(value) ? value : 1;
}
