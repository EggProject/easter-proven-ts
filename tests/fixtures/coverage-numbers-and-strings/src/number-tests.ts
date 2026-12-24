import type { PositiveOrZeroNumber, PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  return Number.isNaN(value) || !Number.isFinite(value) || value < 0 ? 0 : value;
}
export function whole(value: number): PositiveOrZeroInteger {
  return Number.isInteger(value) && value >= 0 && value < 100 ? value : 0;
}
export function wholeWrong(value: number): PositiveOrZeroInteger {
  return Number.isInteger(value) && value < 100 ? value : 0;
}
