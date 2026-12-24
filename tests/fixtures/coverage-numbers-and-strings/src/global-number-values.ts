import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveOrZeroNumber {
  return value >= 0 && value < Infinity ? value : 0;
}
export function keptWrong(value: number): PositiveOrZeroNumber {
  return value >= 0 && value <= Infinity ? value : 0;
}
export function known(): PositiveOrZeroNumber {
  const value = NaN;
  return value === value ? -1 : 1;
}
export function knownWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value > 100 ? NaN : value;
}
