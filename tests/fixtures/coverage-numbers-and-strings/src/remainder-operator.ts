import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function remainder(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value % 10;
}

export function lastDigit(value: PositiveOrZeroInteger): PositiveOrZeroInteger {
  let digit: number = value;
  digit %= 10;
  return digit;
}

export function belowTen(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return 10 - (value % 10);
}

export function remainderWrong(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) ? value % 10 : 0;
}

export function belowNineWrong(value: PositiveOrZeroInteger): PositiveOrZeroNumber {
  return 8 - (value % 10);
}
