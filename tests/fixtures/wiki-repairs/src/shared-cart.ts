import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };
type Cart = { readonly items: readonly Item[] };

export function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, item] };
}
