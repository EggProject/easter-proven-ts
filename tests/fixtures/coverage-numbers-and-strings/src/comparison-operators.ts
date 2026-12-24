import type { PositiveNumber } from "@easter-proven-ts/types";

export function kept(value: number): PositiveNumber {
  return value > 0 && value < Infinity ? value : 1;
}
export function keptWrong(value: number): PositiveNumber {
  return value >= 0 && value < Infinity ? value : 1;
}
export function limitedWrong(value: number): PositiveNumber {
  return value > 0 && value <= Infinity ? value : 1;
}
