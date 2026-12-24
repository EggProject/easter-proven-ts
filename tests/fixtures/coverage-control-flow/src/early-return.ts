import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  }
  if (value < 0) {
    return 0;
  }
  return value;
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  if (!Number.isFinite(value)) {
    return 0;
  }
  return value;
}
