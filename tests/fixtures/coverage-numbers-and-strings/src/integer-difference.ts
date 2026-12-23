import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function distance(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroInteger {
  return left > right ? left - right : right - left;
}

export function distanceByReturn(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroInteger {
  if (left > right) {
    return left - right;
  }
  return right - left;
}
