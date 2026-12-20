import type { NonEmptyString, NonNegative, Owned, PositiveInt } from "@easter-proven-ts/types";

// Each function breaks an element condition; z3 finds a counterexample.

type Item = { readonly sku: NonEmptyString; readonly price: NonNegative; readonly quantity: PositiveInt };

interface Cart {
  readonly items: readonly Item[];
}

function count(...prices: NonNegative[]): number {
  return prices.length;
}

export function firstPrice(prices: readonly NonNegative[]): NonNegative {
  return prices[0];
}

export function pair(first: NonNegative): readonly NonNegative[] {
  return [first, first - 1];
}

export function addEmptyItem(cart: Owned<Cart>, item: Item): Cart {
  return { items: [...cart.items, { ...item, sku: "" }] };
}

export function firstAboveWrong(prices: readonly NonNegative[], limit: NonNegative): NonNegative {
  for (const price of prices) {
    return price - limit;
  }
  return 0;
}

export function countNegative(first: NonNegative): number {
  return count(first, -first - 1);
}

export function pushNegative(prices: NonNegative[]): void {
  prices.push(-1);
}

export function storeNegative(prices: NonNegative[]): void {
  prices[0] = -1;
}
