import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Each fold or sort breaks a contract; z3 finds a counterexample.

type Item = { readonly price: PositiveOrZeroNumber };

// Two prices of Number.MAX_VALUE add up to Infinity.
export function unguardedSum(items: readonly Item[]): PositiveOrZeroNumber {
  return items.reduce(
    (total: number, item: Item): number => total + item.price,
    0,
  );
}

// The accumulator parameter is PositiveOrZeroNumber, but a negative value makes the
// running total negative after one iteration.
export function negativeTotal(values: readonly number[]): number {
  return values.reduce(
    (total: PositiveOrZeroNumber, value: number): number => total + value,
    0,
  );
}

// The comparator takes PositiveOrZeroNumber arguments, but the elements are any numbers.
export function sortedAny(values: readonly number[]): number {
  const sorted = values.toSorted(
    (left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): number =>
      left - right,
  );
  return sorted.length;
}

// The accumulator equals the length, not one more.
export function lengthMinusCountMinusOne(
  values: readonly number[],
): PositiveOrZeroNumber {
  const count = values.reduce(
    (total: number, value: number): number =>
      value === value ? total + 1 : total + 1,
    0,
  );
  return values.length - count - 1;
}

// The second element is not smaller than the first one.
export function negativeSpread(
  values: readonly PositiveOrZeroNumber[],
): PositiveOrZeroNumber {
  const sorted = values.toSorted(
    (left: number, right: number): number => left - right,
  );
  return sorted.length > 1 ? sorted[0] - sorted[1] : 0;
}
