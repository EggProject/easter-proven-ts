import type { NegativeOrZeroInteger, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function floatBelow(): PositiveOrZeroNumber {
  let sum = 0;
  while (sum < 1) {
    sum = sum + 0.1;
  }
  return 1;
}

export function integerStepDown(limit: NegativeOrZeroInteger): PositiveOrZeroNumber {
  let count = 0;
  while (count > limit) {
    count = count - 1;
  }
  return 1;
}

// The value is rounded to zero in the end.
export function shrinksToZero(): PositiveOrZeroNumber {
  let value = 1;
  while (value > 0) {
    value = value * 0.1;
  }
  return 1;
}

export function halves(count: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let rest = count;
  while (rest > 0) {
    rest = Math.floor(rest / 2);
  }
  return 1;
}

export function eitherSide(left: PositiveOrZeroInteger, right: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let low = left;
  let high = right;
  while (low < high) {
    if (low % 2 === 0) {
      low = low + 1;
    } else {
      high = high - 1;
    }
  }
  return 1;
}

export function untilNumber(limit: PositiveOrZeroInteger): PositiveOrZeroNumber {
  let count = 0;
  while (count !== limit) {
    if (count > limit) {
      return 0;
    }
    count = count + 1;
  }
  return 1;
}
