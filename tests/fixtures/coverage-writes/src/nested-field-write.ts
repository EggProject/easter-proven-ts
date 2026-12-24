import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly item: { price: PositiveOrZeroNumber };
}
export function changed(basket: Basket): void {
  basket.item.price = 1;
}
export function changedWrong(basket: Basket): void {
  basket.item.price = -1;
}
