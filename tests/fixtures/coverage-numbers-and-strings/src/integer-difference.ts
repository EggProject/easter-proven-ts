import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function distance(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroInteger {
  return left > right ? left - right : right - left;
}

export function distanceTested(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroInteger {
  const result = left > right ? left - right : right - left;
  if (!Number.isInteger(result) || result < 0 || result > 9007199254740991) {
    throw new RangeError("not a distance");
  }
  return result;
}

export function distanceWrong(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroInteger {
  return left > right ? right - left : left - right;
}
