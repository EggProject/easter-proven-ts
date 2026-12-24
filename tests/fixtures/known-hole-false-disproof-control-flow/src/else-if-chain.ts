import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function absolute(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  } else if (value < 0) {
    return -value;
  }
  return value;
}

export function testedInAnElseIf(value: number): PositiveOrZeroNumber {
  if (value === 5) {
    return 5;
  } else if (!Number.isFinite(value) || value < 0) {
    throw new RangeError("invalid value");
  }
  return value;
}

export function testedInABranch(value: number, isFree: boolean): PositiveOrZeroNumber {
  if (isFree) {
    if (!Number.isFinite(value) || value < 0) {
      return 0;
    }
  } else {
    return 1;
  }
  return value;
}
