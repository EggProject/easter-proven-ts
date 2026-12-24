import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(rows: readonly (readonly number[])[]): PositiveOrZeroNumber {
  let count = 0;
  outer: for (const row of rows) {
    for (const value of row) {
      if (value < 0) {
        continue outer;
      }
    }
    count = 1;
  }
  return count;
}
