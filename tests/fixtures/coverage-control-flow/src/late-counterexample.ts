import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The counterexample needs more iterations than the three that are written out first.
export function tenWrong(): PositiveOrZeroNumber {
  let count = 0;
  for (let index = 0; index < 10; index++) {
    count = count + 1;
  }
  return 9 - count;
}
export function ten(): PositiveOrZeroNumber {
  let count = 0;
  for (let index = 0; index < 10; index++) {
    count = count + 1;
  }
  return 10 - count;
}
export function elevenItemsWrong(items: readonly number[]): PositiveOrZeroNumber {
  let count = 0;
  for (const item of items) {
    count = count + 1;
  }
  return count === 11 ? -1 : count;
}
