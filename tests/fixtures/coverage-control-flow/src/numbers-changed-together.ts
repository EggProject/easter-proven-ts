import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function difference(values: readonly number[]): PositiveOrZeroNumber {
  let up: number = 0;
  let along: number = 0;
  for (const value of values) {
    if (value > 0) {
      up = up + 1;
      along = along + 1;
    }
  }
  return up - along;
}
export function differenceWrong(values: readonly number[]): PositiveOrZeroNumber {
  let up: number = 0;
  let along: number = 0;
  for (const value of values) {
    if (value > 0) {
      along = along + 1;
    }
    up = up + 1;
  }
  return along - up;
}
