import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function isPositiveOrZeroNumber(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0;
}

export function guarded(value: number): PositiveOrZeroNumber {
  return isPositiveOrZeroNumber(value) ? value : 0;
}
export function isPositiveOrZeroNumberWrong(value: number): value is PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= -1;
}
