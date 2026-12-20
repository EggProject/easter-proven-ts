import type { NonNegative, PositiveInt } from "@easter-proven-ts/types";

// Each function is proven only because the prover runs reduce and
// reduceRight as loops with inferred invariants, and models sort and
// toSorted as permutations whose elements keep their facts.

type Item = { readonly price: NonNegative; readonly quantity: PositiveInt };

// reduce with a callback of one expression: it is inlined, and the guard
// keeps the sum finite.
export function guardedSum(items: readonly Item[]): NonNegative {
  return items.reduce(
    (total: number, item: Item): number => (total + item.price === Infinity ? total : total + item.price),
    0,
  );
}

// reduceRight with a callback of several statements: its declared return
// type gives the accumulator its facts.
export function guardedSumFromTheRight(items: readonly Item[]): NonNegative {
  return items.reduceRight((total: NonNegative, item: Item): NonNegative => {
    const next = total + item.price;
    return next === Infinity ? total : next;
  }, 0);
}

// toSorted: every element of the result is an element of the array.
export function smallest(values: readonly NonNegative[]): NonNegative {
  const sorted = values.toSorted((left: number, right: number): number => left - right);
  return sorted.length > 0 ? sorted[0] : 0;
}

// sort of a copy: the same, for the array sort returns.
export function smallestOfACopy(values: readonly NonNegative[]): NonNegative {
  const sorted = [...values].sort((left: number, right: number): number => left - right);
  return sorted.length > 0 ? sorted[0] : 0;
}
