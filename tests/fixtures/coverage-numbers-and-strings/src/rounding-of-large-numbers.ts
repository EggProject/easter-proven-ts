import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

export function grown(value: PositiveOrZeroNumber): PositiveNumber {
  return Math.min(value, 1000) + 1;
}
export function grownWrong(value: PositiveOrZeroNumber): PositiveNumber {
  return value > 0 ? value + 1 - value : 1;
}
