import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

export function store(cart: Cart, item: Item): void {
  cart.items.push({ price: item.price });
}
