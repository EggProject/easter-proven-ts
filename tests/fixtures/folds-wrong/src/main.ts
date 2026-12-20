import type { NonNegative } from "@easter-proven-ts/types";

// Each fold or sort breaks a contract; z3 finds a counterexample.

type Item = { readonly price: NonNegative };

// Two prices of Number.MAX_VALUE add up to Infinity.
export function unguardedSum(items: readonly Item[]): NonNegative {
  return items.reduce((total: number, item: Item): number => total + item.price, 0);
}

// The accumulator parameter is NonNegative, but a negative value makes the
// running total negative after one iteration.
export function negativeTotal(values: readonly number[]): number {
  return values.reduce((total: NonNegative, value: number): number => total + value, 0);
}

// The comparator takes NonNegative arguments, but the elements are any numbers.
export function sortedAny(values: readonly number[]): number {
  const sorted = values.toSorted((left: NonNegative, right: NonNegative): number => left - right);
  return sorted.length;
}
