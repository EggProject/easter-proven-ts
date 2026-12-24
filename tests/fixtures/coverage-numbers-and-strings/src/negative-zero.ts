import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function inverse(): PositiveOrZeroNumber {
  const value = -0;
  return 1 / value < 0 ? 1 : -1;
}
export function inverseWrong(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return value === 0 && 1 / value < 0 ? -1 : 1;
}
