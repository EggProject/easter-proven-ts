import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function step(value: 1 | 2): PositiveOrZeroNumber {
  return value - 1;
}
export function stepWrong(value: 1 | 2): PositiveOrZeroNumber {
  return value - 2;
}
