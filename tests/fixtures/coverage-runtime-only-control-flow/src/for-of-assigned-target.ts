import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function capped(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let found: PositiveOrZeroNumber = 0;
  for (found of prices) {
    if (found > 100) {
      return -100;
    }
  }
  return found;
}

export function lastInAPattern(): PositiveOrZeroNumber {
  let last: number = 1;
  for ([last] of [[-1]]) {}
  return last;
}
