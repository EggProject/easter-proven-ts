import type {
  PositiveOrZeroNumber,
  PositiveInteger,
} from "@easter-proven-ts/types";

// Each function is proven only because the prover runs reduce and
// reduceRight as loops with inferred invariants, and models sort and
// toSorted as permutations whose elements keep their facts.

type Item = {
  readonly price: PositiveOrZeroNumber;
  readonly quantity: PositiveInteger;
};

// reduce with a callback of one expression: it is inlined, and the guard
// keeps the sum finite.
export function guardedSum(items: readonly Item[]): PositiveOrZeroNumber {
  return items.reduce(
    (total: number, item: Item): number =>
      total + item.price === Infinity ? total : total + item.price,
    0,
  );
}

// reduceRight with a callback of several statements: its declared return
// type gives the accumulator its facts.
export function guardedSumFromTheRight(
  items: readonly Item[],
): PositiveOrZeroNumber {
  return items.reduceRight(
    (total: PositiveOrZeroNumber, item: Item): PositiveOrZeroNumber => {
      const next = total + item.price;
      return next === Infinity ? total : next;
    },
    0,
  );
}

// toSorted: every element of the result is an element of the array.
export function smallest(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  const sorted = values.toSorted(
    (left: number, right: number): number => left - right,
  );
  return sorted.length > 0 ? sorted[0] : 0;
}

// sort of a copy: the same, for the array sort returns.
export function smallestOfACopy(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  const sorted = [...values].sort(
    (left: number, right: number): number => left - right,
  );
  return sorted.length > 0 ? sorted[0] : 0;
}

// The accumulator counts the elements, so it equals the length at the end.
export function lengthMinusCount(
  values: readonly number[],
): PositiveOrZeroNumber {
  const count = values.reduce(
    (total: number, value: number): number =>
      value === value ? total + 1 : total + 1,
    0,
  );
  return values.length - count;
}

// A comparison by a difference puts the smaller number first.
export function spread(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  const sorted = values.toSorted(
    (left: number, right: number): number => left - right,
  );
  return sorted.length > 1 ? sorted[1] - sorted[0] : 0;
}

// The same for objects that are compared by a number in them.
export function priceSpread(items: readonly Item[]): PositiveOrZeroNumber {
  const sorted = items.toSorted(
    (left: Item, right: Item): number => left.price - right.price,
  );
  return sorted.length > 1 ? sorted[1].price - sorted[0].price : 0;
}
