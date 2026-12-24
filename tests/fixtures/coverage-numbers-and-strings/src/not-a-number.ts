import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  return value !== value ? 0 : 1;
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  return value < 0 ? 0 : value;
}
