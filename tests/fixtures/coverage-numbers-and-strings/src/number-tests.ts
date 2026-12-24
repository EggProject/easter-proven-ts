import type { PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function known(value: number): PositiveOrZeroNumber {
  return Number.isNaN(value) ? 0 : Math.max(0, Math.min(value, 100));
}
export function knownWrong(value: number): PositiveOrZeroNumber {
  return Number.isNaN(value) ? value : 1;
}
export function finite(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0 ? value : 0;
}
export function finiteWrong(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) || value < 0 ? 0 : value;
}
export function whole(value: number): PositiveOrZeroInteger {
  return Number.isInteger(value) && value >= 0 && value < 100 ? value : 0;
}
export function wholeWrong(value: number): PositiveOrZeroInteger {
  return Number.isInteger(value) && value < 100 ? value : 0;
}
