import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Basket {
  readonly item: { readonly price: PositiveOrZeroNumber };
}
export function price(basket: Basket): PositiveOrZeroNumber {
  return basket.item.price;
}
export function priceWrong(basket: Basket): PositiveOrZeroNumber {
  return basket.item.price - 1;
}
