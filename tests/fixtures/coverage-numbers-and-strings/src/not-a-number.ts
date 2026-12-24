import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  return value === value && value >= 0 && value <= 5 ? value : 0;
}
export function limited(value: number): PositiveOrZeroNumber {
  return value !== value ? 0 : Math.max(0, Math.min(value, 5));
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  return value !== value ? value : 1;
}
