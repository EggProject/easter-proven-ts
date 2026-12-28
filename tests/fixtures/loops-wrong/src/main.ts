import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Each loop breaks its contract; unrolling the loop gives a counterexample.

type Item = { readonly price: PositiveOrZeroNumber };

// Two prices of Number.MAX_VALUE add up to Infinity, which is not PositiveOrZeroNumber.
export function unguardedTotal(items: readonly Item[]): PositiveOrZeroNumber {
  let total = 0;
  for (const item of items) {
    total = total + item.price;
  }
  return total;
}

// Starting at 1, one step down by 3 ends at -2.
export function stepDown(start: PositiveOrZeroNumber): PositiveOrZeroNumber {
  let current = start;
  while (current > 0) {
    current = current - 3;
  }
  return current;
}

// The callback parameter is PositiveOrZeroNumber, but the running total can reach Infinity.
export function forEachUnguarded(items: readonly Item[]): PositiveOrZeroNumber {
  let total = 0;
  items.forEach((item: Item): void => {
    total = total + item.price;
  });
  return total;
}

// The second loop starts with a count of the first one, but the total has nothing
// to do with it: the counterexample of the second loop is real.
export function besideAnotherLoop(items: readonly Item[]): PositiveOrZeroNumber {
  let count = 0;
  for (const item of items) {
    count = 1 - count;
  }
  let total = 0;
  for (const item of items) {
    count = 1 - count;
    total = total - 1;
  }
  return total;
}
