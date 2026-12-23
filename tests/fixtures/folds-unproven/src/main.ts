import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly price: PositiveOrZeroNumber };

// Folds and sorts whose obligations the prover cannot decide: each is CP200
// with what was tried, never a silent pass.

// The count equals the length, but no candidate relates the accumulator to
// the length of the array.
export function lengthMinusCount(values: readonly number[]): PositiveOrZeroNumber {
  const count = values.reduce((total: number, value: number): number => (value === value ? total + 1 : total + 1), 0);
  return values.length - count;
}

// The order of the elements after sorting is not modelled.
export function spread(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = values.toSorted((left: number, right: number): number => left - right);
  return sorted.length > 1 ? sorted[1] - sorted[0] : 0;
}

// The order of objects after sorting is not modelled either.
export function priceSpread(items: readonly Item[]): PositiveOrZeroNumber {
  const sorted = items.toSorted((left: Item, right: Item): number => left.price - right.price);
  return sorted.length > 1 ? sorted[1].price - sorted[0].price : 0;
}

// The comparator must declare the types of its parameters and its result:
// rule 1 reports it, and the sorted array is not analysed.
export function untypedComparator(values: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  const sorted = values.toSorted((left, right) => left - right);
  return sorted.length > 0 ? sorted[0] : 0;
}
