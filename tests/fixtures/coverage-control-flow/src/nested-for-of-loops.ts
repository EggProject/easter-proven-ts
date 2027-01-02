import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function largest(rows: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber {
  let found = 0;
  for (const row of rows) {
    for (const price of row) {
      found = Math.max(found, price);
    }
  }
  return found;
}
export function largestWrong(rows: readonly (readonly PositiveOrZeroNumber[])[]): PositiveOrZeroNumber {
  let found = 0;
  for (const row of rows) {
    for (const price of row) {
      found = Math.min(found, -price);
    }
  }
  return found;
}
