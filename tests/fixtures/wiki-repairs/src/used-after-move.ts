import type { Owned, PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

function addItem(cart: Owned<Cart>, item: Owned<Item>): Cart {
  cart.items.push(item);
  return cart;
}

export function priceAfterAdding(
  cart: Owned<Cart>,
  price: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  const item: Item = { price };
  const added = item.price;
  addItem(cart, item);
  return added;
}
