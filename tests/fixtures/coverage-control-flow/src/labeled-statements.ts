import type { NonNegative } from "@easter-proven-ts/types";

export function firstPositive(rows: readonly (readonly NonNegative[])[]): NonNegative {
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
