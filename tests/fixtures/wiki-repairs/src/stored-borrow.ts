import type { NonNegative } from "@easter-proven-ts/types";

type Item = { price: NonNegative };
type Cart = { items: Item[] };

export function store(cart: Cart, item: Item): void {
  cart.items.push({ price: item.price });
}
