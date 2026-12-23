import type { NonEmptyString, PositiveOrZeroNumber, Owned, PositiveInteger } from "@easter-proven-ts/types";

// Each function is proven only because the prover knows the conditions of
// array elements: an element read carries the condition of the elements, and
// an array literal proves each element.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

interface Cart {
  readonly items: readonly Item[];
}

function count(...prices: PositiveOrZeroNumber[]): number {
  return prices.length;
}

// An element read carries the condition of the elements; the length guard keeps the index in bounds.
export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices.length > 0 ? prices[0] : 0;
}

// Elements that are objects too.
export function firstItemPrice(cart: Cart): PositiveOrZeroNumber {
  return cart.items.length > 0 ? cart.items[0].price : 0;
}

// An array literal proves each element.
export function pair(first: PositiveOrZeroNumber, second: PositiveOrZeroNumber): readonly PositiveOrZeroNumber[] {
  return [first, second / 2];
}

// The elements of a spread keep their conditions.
export function addItem(cart: Owned<Cart>, item: Owned<Item>): Cart {
  return { items: [...cart.items, item] };
}

// for...of gives every element the condition of the elements.
export function firstAbove(prices: readonly PositiveOrZeroNumber[], limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  for (const price of prices) {
    if (price > limit) {
      return price - limit;
    }
  }
  return 0;
}

// The arguments of a rest parameter are its elements.
export function countOf(first: PositiveOrZeroNumber): number {
  return count(first, first / 2);
}

// An element added to a mutable array is proven.
export function appended(prices: PositiveOrZeroNumber[], price: PositiveOrZeroNumber): number {
  prices.push(price / 2);
  return prices.length;
}
