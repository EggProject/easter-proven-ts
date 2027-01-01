import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function firstPositive(rows: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber {
  let found = 0;
  outer: for (const row of rows) {
    for (const value of row) {
      if (value > 0) {
        found = value;
        break outer;
      }
    }
  }
  return found;
}
export function firstPositiveWrong(rows: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber {
  let found = 0;
  outer: for (const row of rows) {
    for (const value of row) {
      if (value > 0) {
        found = -value;
        break outer;
      }
    }
  }
  return found;
}
