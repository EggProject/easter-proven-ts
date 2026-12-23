import type { NonEmptyString, PositiveOrZeroNumber, Owned, PositiveInteger } from "@easter-proven-ts/types";

// Each function breaks an element condition; z3 finds a counterexample.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

interface Cart {
  readonly items: readonly Item[];
}

function count(...prices: PositiveOrZeroNumber[]): number {
  return prices.length;
}

export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[0];
}

export function pair(first: PositiveOrZeroNumber): readonly PositiveOrZeroNumber[] {
  return [first, first - 1];
}

export function addEmptyItem(cart: Owned<Cart>, item: Item): Cart {
  return { items: [...cart.items, { ...item, sku: "" }] };
}

export function firstAboveWrong(prices: readonly PositiveOrZeroNumber[], limit: PositiveOrZeroNumber): PositiveOrZeroNumber {
  for (const price of prices) {
    return price - limit;
  }
  return 0;
}

export function countNegative(first: PositiveOrZeroNumber): number {
  return count(first, -first - 1);
}

export function pushNegative(prices: PositiveOrZeroNumber[]): void {
  prices.push(-1);
}

export function storeNegative(prices: PositiveOrZeroNumber[]): void {
  prices[0] = -1;
}
