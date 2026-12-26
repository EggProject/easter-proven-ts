import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// count is 0 or 1 after the first loop, and the second one starts with it.
export function evenOrOdd(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0;
  for (const value of values) {
    count = 1 - count;
  }
  let total = count;
  for (const value of values) {
    total = total * 1;
  }
  return total;
}
export function evenOrOddWrong(values: readonly number[]): PositiveOrZeroNumber {
  let count = 0;
  for (const value of values) {
    count = 1 - count;
  }
  let total = count;
  for (const value of values) {
    total = total - 2;
  }
  return total;
}
