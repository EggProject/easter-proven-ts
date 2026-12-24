import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function negated(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) && value < 0 ? -value : 0;
}
export function negatedWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return -value;
}
