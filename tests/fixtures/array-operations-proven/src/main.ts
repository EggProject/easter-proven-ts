import type { NonEmptyString, PositiveOrZeroNumber, Owned, Percent, PositiveInteger } from "@easter-proven-ts/types";

// Each function is proven only because the prover models the array method
// it calls: map, filter and flatMap make arrays whose elements are known;
// every, some, find and includes are quantifiers over the elements.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

interface Cart {
  readonly items: readonly Item[];
}

function lineTotal(item: Item): PositiveOrZeroNumber {
  const total = item.price * item.quantity;
  return total === Infinity ? 0 : total;
}

// map: every element of the result is the callback applied to an element.
export function halfPrices(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): number => item.price / 2);
}

// map with a callback that is not one expression: the elements satisfy its return type.
export function lineTotals(items: readonly Item[]): readonly PositiveOrZeroNumber[] {
  return items.map((item: Item): PositiveOrZeroNumber => {
    const total = lineTotal(item);
    return total;
  });
}

// every: when it is true, every element satisfies the callback.
export function firstWhenAllPositive(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && values.every((value: number): boolean => Number.isFinite(value) && value > 0)) {
    return values[0];
  }
  return 0;
}

// some: when it is false, no element satisfies the callback.
export function firstWhenNoneInvalid(values: readonly number[]): PositiveOrZeroNumber {
  if (values.length > 0 && !values.some((value: number): boolean => !(Number.isFinite(value) && value >= 0))) {
    return values[0];
  }
  return 0;
}

// find: an element that satisfies the callback, or undefined.
export function priceAboveTen(items: readonly Item[]): PositiveOrZeroNumber {
  const found = items.find((item: Item): boolean => item.price > 10);
  return found === undefined ? 0 : found.price - 10;
}

// includes: when it is true, the searched value is one of the elements.
export function allowedRate(rate: number): Percent {
  const allowed = [0, 10, 50];
  return allowed.includes(rate) ? rate : 0;
}

// filter: every element of the result satisfies the callback.
export function validPrices(values: readonly number[]): readonly PositiveOrZeroNumber[] {
  return values.filter((value: number): boolean => Number.isFinite(value) && value >= 0);
}

// flatMap: every element of the result is an element of an array the callback returns.
export function allItems(carts: Owned<readonly Cart[]>): readonly Item[] {
  return carts.flatMap((cart: Owned<Cart>): readonly Item[] => cart.items);
}
