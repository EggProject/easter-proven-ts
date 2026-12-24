import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function between(value: number): PositiveOrZeroNumber {
  return Number.isNaN(value) ? 0 : Math.max(0, Math.min(value, 100));
}
export function betweenWrong(value: number): PositiveOrZeroNumber {
  return Math.max(0, Math.min(value, 100));
}
