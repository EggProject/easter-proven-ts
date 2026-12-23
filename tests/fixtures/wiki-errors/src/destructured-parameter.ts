import type { NonNegative } from "@easter-proven-ts/types";

type Item = { readonly price: NonNegative };

export function priceOf({ price }: Item): NonNegative {
  return price;
}
