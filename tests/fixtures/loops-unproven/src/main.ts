import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Loops whose obligations the prover cannot decide: each is CP200 with the
// loop, the obligation and what was tried, never a silent pass.

// down falls whenever up grows, so their sum stays 10. Neither of them follows from the
// number of iterations, and no candidate adds two variables up.
export function constantSum(values: readonly number[]): PositiveOrZeroNumber {
  let up = 0;
  let down = 10;
  for (const value of values) {
    if (value > 0) {
      up = up + 1;
      down = down - 1;
    }
  }
  return up + down - 10;
}
