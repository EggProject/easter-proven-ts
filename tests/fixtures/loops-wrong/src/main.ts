import type { NonNegative } from "@easter-proven-ts/types";

// Each loop breaks its contract; unrolling the loop gives a counterexample.

type Item = { readonly price: NonNegative };

// Two prices of Number.MAX_VALUE add up to Infinity, which is not NonNegative.
export function unguardedTotal(items: readonly Item[]): NonNegative {
  let total = 0;
  for (const item of items) {
    total = total + item.price;
  }
  return total;
}

// Starting at 1, one step down by 3 ends at -2.
export function stepDown(start: NonNegative): NonNegative {
  let current = start;
  while (current > 0) {
    current = current - 3;
  }
  return current;
}

// The callback parameter is NonNegative, but the running total can reach Infinity.
export function forEachUnguarded(items: readonly Item[]): NonNegative {
  let total = 0;
  items.forEach((item: Item): void => {
    total = total + item.price;
  });
  return total;
}
