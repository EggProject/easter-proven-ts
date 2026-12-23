import type { NonEmptyString, PositiveOrZeroNumber, Percent, PositiveInteger } from "@easter-proven-ts/types";

// Each function uses an array method wrongly; z3 finds a counterexample.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

export function pricesMinusOne(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): number => item.price - 1);
}

export function firstWhenAllNonZero(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && values.every((value: number): boolean => value !== 0)) {
    return values[0];
  }
  return 0;
}

export function firstWhenSomePositive(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && values.some((value: number): boolean => value > 0)) {
    return values[0];
  }
  return 0;
}

export function priceAboveTenMinusTwenty(items: readonly Item[]): PositiveOrZeroNumber {
  const found = items.find((item: Item): boolean => item.price > 10);
  return found === undefined ? 0 : found.price - 20;
}

export function allowedRate(rate: number): Percent {
  const allowed = [0, 10, 150];
  return allowed.includes(rate) ? rate : 0;
}

export function positiveOrZeroPrices(values: readonly number[]): readonly PositiveOrZeroNumber[] {
  return values.filter((value: number): boolean => value >= 0);
}

export function flattened(lists: readonly (readonly number[])[]): readonly PositiveOrZeroNumber[] {
  return lists.flatMap((list: readonly number[]): readonly number[] => list);
}

export function mappedCount(values: readonly number[]): number {
  const mapped = values.map((value: PositiveOrZeroNumber): number => value);
  return mapped.length;
}
