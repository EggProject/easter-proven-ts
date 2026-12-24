import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  return isNaN(value) || !isFinite(value) || value < 0 ? 0 : value;
}
