import type { NonNegative } from "@easter-proven-ts/types";

type Item = { readonly price: NonNegative };

export function priceOf(item: Item): NonNegative {
  const { price } = item;
  return price;
}
