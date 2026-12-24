import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

export function rounded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.round(value);
}
export function truncated(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.trunc(value);
}
export function truncatedWrong(value: PositiveNumber): PositiveNumber {
  return Math.trunc(value);
}
