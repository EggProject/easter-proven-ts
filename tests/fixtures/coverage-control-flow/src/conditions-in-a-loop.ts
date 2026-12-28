import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Each condition uses the value before it twice, and bounded unrolling executes the
// body three times. The text of the values once grew to more than 8 GB here.
export function largest(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let result: PositiveOrZeroNumber = 0;
  for (const value of values) {
    if (value > 1) { result = Math.max(result, value); }
    if (value > 2) { result = Math.max(result, value); }
    if (value > 3) { result = Math.max(result, value); }
  }
  return result;
}

export function largestWrong(values: readonly number[]): PositiveOrZeroNumber {
  let result: number = 0;
  for (const value of values) {
    if (value > 1) { result = Math.max(result, value); }
    if (value > 2) { result = Math.max(result, value); }
    if (value < 3) { result = Math.min(result, value); }
  }
  return result;
}
