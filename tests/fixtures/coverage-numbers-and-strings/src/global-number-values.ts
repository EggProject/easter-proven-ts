import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value < Infinity ? value : 0;
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  return value > 0 ? 1 : NaN;
}
