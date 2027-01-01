import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function keptSum(values: readonly number[]): PositiveOrZeroNumber {
  let up: number = 0;
  let down: number = 10;
  for (const value of values) {
    if (value > 0) {
      up = up + 1;
      down = down - 1;
    }
  }
  return up + down - 10;
}
export function keptSumWrong(values: readonly number[]): PositiveOrZeroNumber {
  let up: number = 0;
  let down: number = 10;
  for (const value of values) {
    if (value > 0) {
      up = up + 1;
      down = down - 2;
    }
  }
  return up + down - 10;
}
