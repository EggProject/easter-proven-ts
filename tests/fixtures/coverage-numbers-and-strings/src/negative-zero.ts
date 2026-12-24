import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

export function inverse(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value === 0 ? 0 : 1;
}
export function inverseWrong(value: PositiveOrZeroNumber): PositiveNumber {
  return value === 0 ? 1 / value : 1;
}
