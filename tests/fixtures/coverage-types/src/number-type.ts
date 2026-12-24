import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function limited(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) && value >= 0 ? value : 0;
}
export function limitedWrong(value: number): PositiveOrZeroNumber {
  return Number.isFinite(value) ? value : 0;
}
