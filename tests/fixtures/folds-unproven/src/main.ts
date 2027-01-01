import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };

// Folds and sorts whose obligations the prover cannot decide: each is CP200
// with what was tried, never a silent pass.

// The largest number is not below the first one, but no candidate compares the accumulator
// with the first element.
export function notBelowTheFirst(
  values: readonly number[],
): PositiveOrZeroNumber {
  const largest = values.reduce(
    (found: number, value: number): number => (value > found ? value : found),
    -Infinity,
  );
  return values.length === 0 || Number.isNaN(values[0]) || largest >= values[0]
    ? 0
    : -1;
}

// The result is wrong, but the prover has no state of the array before the sort that gives a
// counterexample for the fields of its elements.
export function negativePriceSpread(
  items: readonly Item[],
): PositiveOrZeroNumber {
  const sorted = items.toSorted(
    (left: Item, right: Item): number => left.price - right.price,
  );
  return sorted.length > 1 ? sorted[0].price - sorted[1].price : 0;
}

// The comparator must declare the types of its parameters and its result:
// rule 1 reports it, and the sorted array is not analysed.
export function untypedComparator(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  const sorted = values.toSorted((left, right) => left - right);
  return sorted.length > 0 ? sorted[0] : 0;
}
