import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function shifted(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) << 1;
}
export function shiftedBack(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) >> 1;
}

export function shiftedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value << 1;
}

export function shiftedBackWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value >> 1;
}

export function moved(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let position = Math.min(value, 100);
  position <<= 2;
  position >>= 1;
  return position;
}
