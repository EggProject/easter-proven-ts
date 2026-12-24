import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function shifted(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) << 1;
}
export function shiftedBack(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) >> 1;
}
