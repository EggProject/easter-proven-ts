import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

const sample: Item = { price: 1 };

export function addSample(cart: Cart): void {
  cart.items.push({ price: sample.price });
}
