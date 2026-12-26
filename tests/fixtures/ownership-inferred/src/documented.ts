import type { NonEmptyString, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };
type Cart = { readonly items: readonly Item[] };

function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, item] };
}

export function priceAfterAdding(cart: Cart, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { name: "tea", price };
  addItem(cart, item);
  return item.price;
}

type MutableItem = { price: PositiveOrZeroNumber };
type MutableCart = { items: MutableItem[] };

function addItemMutable(cart: MutableCart, item: MutableItem): MutableCart {
  cart.items.push(item);
  return cart;
}

export function added(cart: MutableCart, price: PositiveOrZeroNumber): MutableCart {
  return addItemMutable(cart, { price });
}
