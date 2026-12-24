import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function absolute(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) ? Math.abs(value) : 0;
}
export function absoluteWrong(value: number): PositiveOrZeroNumber {
  return Math.abs(value);
}
