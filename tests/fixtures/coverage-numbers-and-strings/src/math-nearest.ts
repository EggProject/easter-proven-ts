import type { PositiveNumber, PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rounded(value: number): PositiveOrZeroNumber {
  return value > -0.5 && value < 5 ? Math.round(value) : 0;
}
export function roundedWrong(value: PositiveNumber): PositiveNumber {
  return Math.round(value);
}
export function truncated(value: number): PositiveOrZeroNumber {
  return value > -1 && value < 5 ? Math.trunc(value) : 0;
}
export function truncatedWrong(value: PositiveNumber): PositiveNumber {
  return Math.trunc(value);
}
