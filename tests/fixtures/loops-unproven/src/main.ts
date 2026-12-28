import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Loops whose obligations the prover cannot decide: each is CP200 with the
// loop, the obligation and what was tried, never a silent pass.

// up and down are always equal, but no library condition or loop condition
// relates them, so no invariant proves up - down >= 0.
export function pairedCounts(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 0;
  for (const value of values) {
    if (value === value) {
      up = up + 1;
      down = down + 1;
    }
  }
  return up - down;
}

// A loop with break is not analysed.
export function firstNegativeIndex(values: readonly number[]): PositiveOrZeroNumber {
  let found = 0;
  for (const value of values) {
    if (value < 0) {
      break;
    }
    found = found + 1;
  }
  return found;
}

// The only element is PositiveOrZeroNumber, so last is too, but no candidate says
// so at the start of an iteration. Unrolling reads the element of each
// iteration at its position, values[0], and finds no counterexample.
export function onlyElement(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length !== 1 || !(Number.isFinite(values[0]) && values[0] >= 0)) {
    return 0;
  }
  let last = 0;
  for (const value of values) {
    last = value;
  }
  return last;
}

// count is 0 or 1, but no candidate says so. The second loop starts from it, so
// unrolling that loop would show a count that no run reaches.
export function laterLoop(values: readonly number[]): PositiveOrZeroNumber {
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
