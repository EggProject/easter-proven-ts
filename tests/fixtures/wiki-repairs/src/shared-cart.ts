import type { NonEmptyString, NonNegative } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: NonNegative };
type Cart = { readonly items: readonly Item[] };

export function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, item] };
}
